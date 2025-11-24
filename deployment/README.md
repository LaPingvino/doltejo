# Doltejo Deployment

This directory contains everything needed to deploy Doltejo on a VPS.

## Quick Start

For Arch Linux VPS:

```bash
curl -fsSL https://raw.githubusercontent.com/yourusername/doltejo/main/deployment/install.sh | sudo bash
```

Or manual installation:

```bash
git clone https://github.com/yourusername/doltejo.git
cd doltejo/deployment
sudo ./install.sh
```

## What's Included

### 📁 Files

- `install.sh` - Automated installation script for Arch Linux
- `DEPLOY.md` - Complete deployment guide with step-by-step instructions
- `ARCHITECTURE.md` - Detailed architecture documentation

### 📁 systemd/

- `doltejo.service` - Systemd service file
- `doltejo.tmpfiles` - Runtime directory configuration

### 📁 arch-package/

- `PKGBUILD` - Arch Linux package build script
- `config.yml` - Production configuration template
- `environment` - Environment variables
- `doltejo.sysusers` - System user configuration

### 📁 caddy/

- `Caddyfile` - Simple reverse proxy configuration

## Installation Methods

### 1. Automated Script (Recommended)

```bash
sudo ./install.sh
```

- Installs all dependencies
- Creates system user and directories
- Builds and installs binaries
- Sets up systemd service
- Configures Caddy

### 2. Package Manager (Future)

```bash
pacman -S doltejo
```

### 3. Manual Installation

Follow the step-by-step guide in `DEPLOY.md`.

## Architecture Overview

```
Internet → Caddy (80/443) → Doltejo (3000/3001)
                          ↓
                     File System
                   (/var/lib/doltejo)
```

- **Port 3000**: Clone proxy (`/clone/*` routes)
- **Port 3001**: Web interface (all other routes)
- **Single binary** handles both servers

## Configuration

### Required Changes

1. **Domain**: Replace `your-domain.com` in configs
2. **JWT Secret**: Change `jwt_secret` in config.yml
3. **Base URL**: Set `base_url` to your domain

### Key Files

- `/etc/doltejo/config.yml` - Main configuration
- `/etc/caddy/Caddyfile` - Reverse proxy setup
- `/var/lib/doltejo/` - Data directory

## Service Management

```bash
# Start/stop service
systemctl start doltejo
systemctl stop doltejo
systemctl restart doltejo

# View logs
journalctl -u doltejo -f

# Check status
systemctl status doltejo
```

## Clone Operations

After deployment, users can clone databases with:

```bash
dolt clone https://your-domain.com/clone/username/database
```

## Security Notes

- Change JWT secret immediately
- Use strong passwords
- Keep config files secure (chmod 600)
- Regular backups recommended
- Review firewall settings

## Troubleshooting

### Service Issues
```bash
journalctl -u doltejo --no-pager
systemctl status doltejo
```

### Network Issues
```bash
ss -tlnp | grep -E ":(3000|3001)"
caddy validate --config /etc/caddy/Caddyfile
```

### Test Endpoints
```bash
curl https://your-domain.com/health
curl https://your-domain.com/clone/test/test
```

## Support

- Read `DEPLOY.md` for detailed instructions
- Check `ARCHITECTURE.md` for system internals
- View application logs for debugging
- Test with `curl` commands above

## File Permissions

```
/etc/doltejo/config.yml       → 640 (root:doltejo)
/etc/doltejo/environment      → 600 (root:root)
/var/lib/doltejo/            → 750 (doltejo:doltejo)
/var/log/doltejo/            → 755 (doltejo:doltejo)
```
