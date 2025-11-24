# Doltejo Deployment Architecture

This document explains the complete architecture of Doltejo when deployed on a VPS with Caddy reverse proxy.

## Overview

Doltejo is a database collaboration platform built on top of Dolt. It consists of a single Go binary that serves both a web interface and a clone proxy for Git-like database operations.

## Architecture Components

```
┌─────────────────┐    ┌──────────────┐    ┌─────────────────┐
│                 │    │              │    │                 │
│   Internet      │────│    Caddy     │────│   Doltejo       │
│   (Port 80/443) │    │ (Port 80/443)│    │ (Ports 3000/1)  │
│                 │    │              │    │                 │
└─────────────────┘    └──────────────┘    └─────────────────┘
                              │
                              │ Reverse Proxy
                              │
                       ┌──────▼──────┐
                       │             │
                       │ File System │
                       │ - SQLite DB │
                       │ - Dolt DBs  │
                       │ - Logs      │
                       │             │
                       └─────────────┘
```

## Port Structure

The Doltejo binary runs **two servers** on different ports:

- **Port 3000**: Clone Proxy Server
  - Handles `dolt clone` operations
  - Endpoint: `/clone/<username>/<database>`
  - Used for Git-like database operations
  - HTTP-based proxy to individual Dolt servers

- **Port 3001**: Web Interface Server
  - Main web application (HTML/CSS/JS)
  - Database browsing, user management, etc.
  - Standard HTTP web server

## URL Routing

### Production (with Caddy)

```
https://your-domain.com/               → localhost:3001 (Web Interface)
https://your-domain.com/users/...      → localhost:3001 (Web Interface)
https://your-domain.com/dashboard      → localhost:3001 (Web Interface)
https://your-domain.com/clone/user/db  → localhost:3000 (Clone Proxy)
```

### Clone Operations

Users can clone databases using:
```bash
dolt clone https://your-domain.com/clone/username/database localdir
```

The clone proxy (port 3000) then:
1. Authenticates the request
2. Starts a user-specific Dolt server if needed
3. Proxies the clone request to that server
4. Returns the database data

## Configuration Flow

### 1. Base URL Configuration

In `/etc/doltejo/config.yml`:
```yaml
server:
  port: 3000                           # Clone proxy port
  host: "127.0.0.1"                    # Bind to localhost
  base_url: "https://your-domain.com"  # Public URL for clone operations
```

The `base_url` is used to generate clone URLs that users see in the web interface.

### 2. Caddy Configuration

In `/etc/caddy/Caddyfile`:
```
your-domain.com {
    reverse_proxy localhost:3001

    handle_path /clone/* {
        reverse_proxy localhost:3000
    }
}
```

This routes:
- Regular web traffic → port 3001 (web interface)
- Clone operations → port 3000 (clone proxy)

## File System Layout

```
/var/lib/doltejo/
├── data/
│   ├── doltejo.db              # SQLite database for users/auth
│   └── dolt-config/            # Dolt configuration
└── databases/
    ├── user1/
    │   ├── database1/          # Dolt database
    │   └── database2/
    └── user2/
        └── database3/

/var/log/doltejo/
├── doltejo.log                 # Application logs
└── security.log                # Security audit logs

/etc/doltejo/
├── config.yml                  # Main configuration
└── environment                 # Environment variables
```

## Service Management

### Systemd Service

The `doltejo.service` manages both servers as a single process:
- Starts both port 3000 and 3001 servers
- Handles graceful shutdown
- Automatic restart on failure
- Security sandboxing

### Process Flow

1. **Startup**: `systemctl start doltejo`
   - Reads config from `/etc/doltejo/config.yml`
   - Starts clone proxy on port 3000
   - Starts web server on port 3001
   - Both servers run in the same process

2. **Runtime**: Two goroutines handle requests
   - Web goroutine serves HTML/API on port 3001
   - Clone goroutine proxies Dolt operations on port 3000

3. **Database Operations**: Clone proxy manages user servers
   - Dynamically starts Dolt servers for users (ports 51000+)
   - Proxies requests to appropriate user server
   - Handles authentication and access control

## Security Model

### Network Security
- All services bind to `127.0.0.1` (localhost only)
- Caddy provides TLS termination and public access
- No direct external access to Doltejo ports

### File Permissions
- Doltejo runs as `doltejo` user (non-root)
- Data directories owned by `doltejo:doltejo`
- Config files have restricted permissions (640/600)

### Process Security
- Systemd sandboxing enabled
- Read-only filesystem except for data directories
- No new privileges allowed
- Private /tmp and /dev

## Development vs Production

### Development Setup
```yaml
server:
  base_url: "http://localhost:3001"    # Points to dev server
```
Clone URLs: `http://localhost:3001/clone/user/db`

### Production Setup
```yaml
server:
  base_url: "https://your-domain.com"  # Points to production domain
```
Clone URLs: `https://your-domain.com/clone/user/db`

## Monitoring and Health

### Health Endpoints
- Web interface: `GET /health` on port 3001
- Clone proxy: `GET /health` on port 3000

### Log Locations
- Systemd journal: `journalctl -u doltejo -f`
- Application logs: `/var/log/doltejo/doltejo.log`
- Caddy logs: `journalctl -u caddy -f`

## Backup Strategy

### Critical Data
1. **User Database**: `/var/lib/doltejo/data/doltejo.db`
   - Contains users, permissions, metadata
   - SQLite database

2. **Dolt Databases**: `/var/lib/doltejo/databases/`
   - Contains all user databases
   - Each subdirectory is a Dolt database

3. **Configuration**: `/etc/doltejo/`
   - Contains secrets and configuration

### Backup Command
```bash
systemctl stop doltejo
tar -czf backup-$(date +%Y%m%d).tar.gz \
  -C /var/lib/doltejo data databases \
  -C /etc doltejo
systemctl start doltejo
```

## Troubleshooting

### Common Issues

1. **Clone operations fail**
   - Check port 3000 is accessible: `ss -tlnp | grep :3000`
   - Check Caddy routing: `caddy validate`
   - Check base_url in config matches domain

2. **Web interface not accessible**
   - Check port 3001 is accessible: `ss -tlnp | grep :3001`
   - Check Caddy is running: `systemctl status caddy`

3. **Service won't start**
   - Check configuration: `journalctl -u doltejo --no-pager`
   - Validate config file syntax
   - Check file permissions

### Port Testing
```bash
# Test clone proxy
curl http://localhost:3000/health

# Test web interface
curl http://localhost:3001/health

# Test through Caddy
curl https://your-domain.com/health
curl https://your-domain.com/clone/test/test
```

This architecture provides a clean separation of concerns while maintaining simplicity - a single binary handles both web and clone operations, with Caddy providing SSL termination and routing based on URL paths.