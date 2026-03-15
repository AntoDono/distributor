# distributor

> ⚡ Vibe coded with AI. Use at your own risk.

A lightweight reverse proxy that routes incoming requests to local backend ports based on the subdomain. Includes a login-protected web admin UI for managing routes.

## Traffic Flow

```
Client → nginx (TLS termination, *.yourdomain.com) → distributor (:4000) → backend app (:3001, :3002, ...)
```

## Ports

| Port | Purpose |
|------|---------|
| 4000 | Reverse proxy — receives forwarded traffic from nginx |
| 4001 | Admin UI + API — manage routes via web dashboard |

## Features

- **WebSocket support** — tunnels upgrade connections through
- **SSE support** — streams server-sent events without buffering
- **Health checks** — dashboard shows live status of each backend
- **Persistent routes** — stored in `routes.json`, survives restarts
- **Single binary** — no external dependencies

## Build

```bash
go build -o distributor .
```

Requires Go 1.21+.

## First Run

```bash
./distributor
```

On first run, you'll be prompted to set an admin username and password. Credentials are stored (bcrypt-hashed) in `config.json`.

After setup, the proxy starts on `:4000` and the admin UI on `:4001`.

## Admin UI

Visit `http://localhost:4001` (or your configured domain) to:

- Add / edit / delete subdomain routes
- View target ports and descriptions
- Check live backend health status

## Route Format (`routes.json`)

```json
{
  "myapp": { "port": 3001, "description": "My app" },
  "api":   { "port": 3002, "description": "API server" }
}
```

Each key is the subdomain. A request to `myapp.yourdomain.com` proxies to `127.0.0.1:3001`.

## nginx Setup

### Wildcard proxy (all subdomains → distributor)

```nginx
server {
    listen 80;
    server_name *.yourdomain.com;

    location / {
        proxy_pass http://127.0.0.1:4000;
        proxy_set_header Host $host;
        proxy_set_header X-Real-IP $remote_addr;
        proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;

        # WebSocket
        proxy_set_header Upgrade $http_upgrade;
        proxy_set_header Connection "upgrade";

        # SSE
        proxy_buffering off;
        proxy_cache off;

        proxy_read_timeout 86400s;
        proxy_send_timeout 86400s;
    }
}
```

### Admin UI subdomain

```nginx
server {
    listen 80;
    server_name admin.yourdomain.com;

    location / {
        proxy_pass http://127.0.0.1:4001;
        proxy_set_header Host $host;
        proxy_set_header X-Real-IP $remote_addr;
    }
}
```

## Systemd Service

```ini
[Unit]
Description=Subdomain Distributor Proxy
After=network.target

[Service]
Type=simple
User=www-data
WorkingDirectory=/opt/distributor
ExecStart=/opt/distributor/distributor
Restart=always
RestartSec=5

[Install]
WantedBy=multi-user.target
```

## Files

| File | Description |
|------|-------------|
| `distributor` | Compiled binary |
| `routes.json` | Route table (auto-created) |
| `config.json` | Admin credentials (auto-created on first run) |

## Security

- Passwords hashed with bcrypt
- Session tokens are cryptographically random, expire after 24h
- Login endpoint serialized to prevent bcrypt DoS
- Health checks run concurrently to prevent blocking
- Admin UI protected — all routes require authentication
