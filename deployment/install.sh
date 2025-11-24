#!/bin/bash

# Doltejo VPS Installation Script
# This script installs and configures Doltejo on Arch Linux

set -e

# Colors for output
RED='\033[0;31m'
GREEN='\033[0;32m'
YELLOW='\033[1;33m'
BLUE='\033[0;34m'
NC='\033[0m' # No Color

# Configuration
DOMAIN=""
EMAIL=""
INSTALL_DIR="/tmp/doltejo-install"

# Functions
log() {
    echo -e "${BLUE}[INFO]${NC} $1"
}

success() {
    echo -e "${GREEN}[SUCCESS]${NC} $1"
}

warning() {
    echo -e "${YELLOW}[WARNING]${NC} $1"
}

error() {
    echo -e "${RED}[ERROR]${NC} $1"
    exit 1
}

check_root() {
    if [[ $EUID -ne 0 ]]; then
        error "This script must be run as root"
    fi
}

check_arch() {
    if ! command -v pacman &> /dev/null; then
        error "This script is designed for Arch Linux"
    fi
}

get_domain() {
    while [[ -z "$DOMAIN" ]]; do
        echo -n "Enter your domain name (e.g., example.com): "
        read -r DOMAIN
        if [[ ! "$DOMAIN" =~ ^[a-zA-Z0-9.-]+\.[a-zA-Z]{2,}$ ]]; then
            warning "Invalid domain format. Please try again."
            DOMAIN=""
        fi
    done
}

get_email() {
    while [[ -z "$EMAIL" ]]; do
        echo -n "Enter your email for Let's Encrypt: "
        read -r EMAIL
        if [[ ! "$EMAIL" =~ ^[^@]+@[^@]+\.[^@]+$ ]]; then
            warning "Invalid email format. Please try again."
            EMAIL=""
        fi
    done
}

install_dependencies() {
    log "Installing system dependencies..."
    pacman -S --needed --noconfirm dolt caddy git go base-devel
    success "Dependencies installed"
}

create_user() {
    log "Creating doltejo system user..."
    if ! id "doltejo" &>/dev/null; then
        useradd -r -s /usr/bin/nologin -d /var/lib/doltejo -c "Doltejo Service" doltejo
    fi
    success "System user created"
}

create_directories() {
    log "Creating directories..."
    mkdir -p /var/lib/doltejo/{data,databases}
    mkdir -p /var/log/doltejo
    mkdir -p /etc/doltejo
    mkdir -p /run/doltejo

    # Set permissions
    chown -R doltejo:doltejo /var/lib/doltejo
    chown -R doltejo:doltejo /var/log/doltejo
    chown -R doltejo:doltejo /run/doltejo
    chmod 750 /var/lib/doltejo
    chmod 755 /var/log/doltejo

    success "Directories created"
}

download_and_build() {
    log "Downloading and building Doltejo..."

    cd /tmp
    if [[ -d "$INSTALL_DIR" ]]; then
        rm -rf "$INSTALL_DIR"
    fi

    git clone https://github.com/yourusername/doltejo.git "$INSTALL_DIR"
    cd "$INSTALL_DIR/doltejo"

    go build -o doltejo ./cmd/doltejo
    go build -o doltejo-admin ./cmd/doltejo-admin

    # Install binaries
    cp doltejo /usr/bin/
    cp doltejo-admin /usr/bin/
    chmod +x /usr/bin/doltejo*

    success "Doltejo built and installed"
}

generate_jwt_secret() {
    openssl rand -base64 32
}

create_config() {
    log "Creating configuration files..."

    JWT_SECRET=$(generate_jwt_secret)

    cat > /etc/doltejo/config.yml << EOF
# Doltejo Production Configuration
server:
  port: 3000
  host: "127.0.0.1"
  base_url: "https://$DOMAIN"
  jwt_secret: "$JWT_SECRET"
  session_name: "doltejo-session"
  database_path: "/var/lib/doltejo/data/doltejo.db"

auth:
  method: "database"
  users: []

dolt:
  data_path: "/var/lib/doltejo/databases"
  default_timeout: "30s"
  anonymous_timeout: "10s"
  max_query_length: 10000
  enable_logging: true
  security_log_path: "/var/log/doltejo/security.log"
  working_area_checking: true
  remote_api:
    enabled: true
    port: 50051
    host: "127.0.0.1"
    read_only: false
    config_dir: "/var/lib/doltejo/data/dolt-config"
EOF

    cat > /etc/doltejo/environment << 'EOF'
# Environment variables for Doltejo
GIN_MODE=release
PORT=3000
EOF

    # Set permissions
    chown root:doltejo /etc/doltejo/config.yml
    chmod 640 /etc/doltejo/config.yml
    chmod 600 /etc/doltejo/environment

    success "Configuration files created"
}

install_systemd_service() {
    log "Installing systemd service..."

    cd "$INSTALL_DIR"
    cp deployment/systemd/doltejo.service /usr/lib/systemd/system/
    cp deployment/systemd/doltejo.tmpfiles /usr/lib/tmpfiles.d/doltejo.conf

    # Create runtime directories
    systemd-tmpfiles --create

    # Reload and enable service
    systemctl daemon-reload
    systemctl enable doltejo

    success "Systemd service installed"
}

configure_caddy() {
    log "Configuring Caddy..."

    cat > /etc/caddy/Caddyfile << EOF
{
    email $EMAIL
}

$DOMAIN {
    reverse_proxy localhost:3001
}

www.$DOMAIN {
    redir https://$DOMAIN{uri}
}
EOF

    # Test configuration
    if caddy validate --config /etc/caddy/Caddyfile; then
        systemctl enable caddy
        success "Caddy configured"
    else
        error "Caddy configuration validation failed"
    fi
}

start_services() {
    log "Starting services..."

    systemctl start doltejo
    if systemctl is-active --quiet doltejo; then
        success "Doltejo service started"
    else
        error "Failed to start Doltejo service"
    fi

    systemctl start caddy
    if systemctl is-active --quiet caddy; then
        success "Caddy service started"
    else
        error "Failed to start Caddy service"
    fi
}

create_admin_user() {
    log "Setting up admin user..."

    echo -n "Create admin user? (y/n): "
    read -r create_admin

    if [[ "$create_admin" =~ ^[Yy]$ ]]; then
        echo -n "Admin username [admin]: "
        read -r admin_user
        admin_user=${admin_user:-admin}

        echo -n "Admin email: "
        read -r admin_email

        echo -n "Admin password: "
        read -rs admin_password
        echo

        # Hash password and create user
        hashed_password=$(echo -n "$admin_password" | /usr/bin/doltejo-admin hash-password)
        /usr/bin/doltejo-admin add-user "$admin_user" "$admin_email" admin "$hashed_password"

        success "Admin user '$admin_user' created"
    fi
}

cleanup() {
    log "Cleaning up..."
    if [[ -d "$INSTALL_DIR" ]]; then
        rm -rf "$INSTALL_DIR"
    fi
    success "Cleanup completed"
}

show_summary() {
    echo
    echo "===================================="
    echo "  Doltejo Installation Complete!    "
    echo "===================================="
    echo
    echo "Web Interface: https://$DOMAIN"
    echo "Logs: journalctl -u doltejo -f"
    echo "Config: /etc/doltejo/config.yml"
    echo "Data: /var/lib/doltejo"
    echo
    echo "Service commands:"
    echo "  Start:   systemctl start doltejo"
    echo "  Stop:    systemctl stop doltejo"
    echo "  Restart: systemctl restart doltejo"
    echo "  Status:  systemctl status doltejo"
    echo
    echo "Test gRPC clone:"
    echo "  dolt clone https://$DOMAIN/username/database"
    echo
}

# Main installation flow
main() {
    echo "==============================="
    echo "  Doltejo VPS Installation     "
    echo "==============================="
    echo

    check_root
    check_arch

    get_domain
    get_email

    install_dependencies
    create_user
    create_directories
    download_and_build
    create_config
    install_systemd_service
    configure_caddy
    start_services
    create_admin_user
    cleanup

    show_summary
}

# Handle interrupts
trap 'error "Installation interrupted"' INT TERM

# Run main function
main "$@"
