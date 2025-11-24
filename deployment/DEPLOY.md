# Doltejo VPS Deployment Guide

This guide covers deploying Doltejo on an Arch Linux VPS using systemd and Caddy.

## Prerequisites

- Arch Linux VPS with root access
- Domain name pointing to your VPS
- Basic familiarity with systemd and Caddy

## Quick Install (Arch Linux)

### 1. Install Dependencies

```bash
# Install required packages
pacman -S dolt caddy git go

# Install from AUR (when available) or build from source
git clone https://github.com/yourusername/doltejo.git
cd doltejo/doltejo
go build -o doltejo ./cmd/doltejo
go build -o doltejo-admin ./cmd/doltejo-admin
```

### 2. Create System User

```bash
# Create doltejo user
useradd -r -s /usr/bin/nologin -d /var/lib/doltejo doltejo

# Create directories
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
```

### 3. Install Binaries and Config

```bash
# Install binaries
cp doltejo /usr/bin/
cp doltejo-admin /usr/bin/
chmod +x /usr/bin/doltejo*

# Install config files
cp deployment/arch-package/config.yml /etc/doltejo/
cp deployment/arch-package/environment /etc/doltejo/

# Secure config files
chown root:doltejo /etc/doltejo/config.yml
chmod 640 /etc/doltejo/config.yml
chmod 600 /etc/doltejo/environment
```

### 4. Configure Doltejo

Edit `/etc/doltejo/config.yml`:

```yaml
server:
  port: 3000
  host: "127.0.0.1"
  base_url: "https://your-domain.com"
  jwt_secret: "CHANGE-THIS-SECRET-NOW"
  database_path: "/var/lib/doltejo/data/doltejo.db"

dolt:
  data_path: "/var/lib/doltejo/databases"
  remote_api:
    enabled: true
    port: 50051
    host: "127.0.0.1"
```

**Important**: Change the `jwt_secret` to a long random string!

### 5. Setup Systemd Service

```bash
# Install service files
cp deployment/systemd/doltejo.service /usr/lib/systemd/system/
cp deployment/systemd/doltejo.tmpfiles /usr/lib/tmpfiles.d/doltejo.conf

# Create runtime directories
systemd-tmpfiles --create

# Enable and start service
systemctl daemon-reload
systemctl enable doltejo
systemctl start doltejo

# Check status
systemctl status doltejo
```

### 6. Configure Caddy

Edit `/etc/caddy/Caddyfile`:

```
your-domain.com {
    reverse_proxy localhost:3001
}

www.your-domain.com {
    redir https://your-domain.com{uri}
}
```

Replace `your-domain.com` with your actual domain.

```bash
# Test config
caddy validate --config /etc/caddy/Caddyfile

# Enable and start Caddy
systemctl enable caddy
systemctl start caddy
```

## Create Admin User

```bash
# Hash a password
doltejo-admin hash-password "your-secure-password"

# Add user to database (or use web interface)
doltejo-admin add-user admin admin@yourdomain.com admin "hashed-password-here"
```

## Testing the Deployment

1. **Web Interface**: Visit `https://your-domain.com`
2. **Health Check**: `curl https://your-domain.com/health`
3. **Clone Test**:
   ```bash
   dolt clone https://your-domain.com/clone/username/database
   ```

## Logs and Monitoring

```bash
# Application logs
journalctl -u doltejo -f

# Application log file
tail -f /var/log/doltejo/doltejo.log

# Caddy logs
journalctl -u caddy -f
```

## Security Notes

- Change `jwt_secret` in production
- Use strong passwords
- Keep config files secure (chmod 600)
- Consider firewall rules
- Regular backups of `/var/lib/doltejo`

## Backup Strategy

```bash
# Stop service
systemctl stop doltejo

# Backup data
tar -czf doltejo-backup-$(date +%Y%m%d).tar.gz \
  -C /var/lib/doltejo data databases

# Restart service
systemctl start doltejo
```

## Troubleshooting

### Service Won't Start
```bash
# Check logs
journalctl -u doltejo --no-pager

# Check config
doltejo --config /etc/doltejo/config.yml --validate
```

### Can't Access Web Interface
```bash
# Check if service is running
systemctl status doltejo

# Check ports
ss -tlnp | grep :3001

# Check Caddy
systemctl status caddy
caddy validate --config /etc/caddy/Caddyfile
```

### gRPC Clone Issues
```bash
# Check gRPC port
ss -tlnp | grep :50051

Test clone proxy directly
curl http://localhost:3000/clone/username/database
```

## Updates

```bash
# Stop service
systemctl stop doltejo

# Update binary
cp new-doltejo /usr/bin/doltejo

# Start service
systemctl start doltejo
```

## Port Summary

- **3000**: Clone proxy server (proxied by Caddy at /clone/*)
- **3001**: Web interface (proxied by Caddy)
- **80/443**: Caddy reverse proxy

The doltejo binary serves both web interface and clone proxy in the same process.