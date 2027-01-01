#!/usr/bin/env bash
# One-command VPS setup for finmgmt using Docker Compose.
#
#   sudo bash deploy/docker-setup.sh -d finance.example.com [--install-docker]
#
# - checks Docker/Compose (optionally installs Docker via get.docker.com)
# - generates a server token in deploy/.env (mode 600) if needed
# - bundles Caddy when ports 80/443 are free; if they are already in use by
#   another service, skips Caddy and binds finmgmt to 127.0.0.1:8787 for your
#   existing reverse proxy
# - builds and starts the stack and waits for /healthz
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
ROOT="$(cd "$SCRIPT_DIR/.." && pwd)"
ENV_FILE="$SCRIPT_DIR/.env"
DOMAIN=""
TOKEN=""
INSTALL_DOCKER=0
MODE="auto"

usage() {
  cat <<'USAGE'
Usage: sudo bash deploy/docker-setup.sh -d DOMAIN [options]

Options:
  -d, --domain DOMAIN      Public domain pointed at this VPS (required, e.g. finance.example.com)
  -t, --token TOKEN        Server token (default: reuse deploy/.env or generate one)
      --install-docker     Install Docker first if it is missing (Linux, get.docker.com)
      --with-caddy         Always bundle Caddy (ports 80/443 must be free)
      --no-caddy           Never bundle Caddy; bind 127.0.0.1:8787 for an existing reverse proxy
  -h, --help               Show this help

The script writes deploy/.env (owner-only), then builds and starts the stack.
It bundles Caddy automatically when ports 80/443 are free; otherwise it runs
only finmgmt on 127.0.0.1:8787 so an existing web server can proxy your domain.

Prerequisites:
  - DNS A/AAAA record for DOMAIN pointing at this VPS
  - ports 22 plus 80/443 open (or your existing reverse proxy listening on them)
USAGE
}

die() {
  printf 'error: %s\n' "$*" >&2
  exit 1
}

while [ $# -gt 0 ]; do
  case "$1" in
    -d|--domain)
      [ $# -ge 2 ] || die "$1 needs a value"
      DOMAIN="$2"
      shift 2
      ;;
    --domain=*)
      DOMAIN="${1#*=}"
      shift
      ;;
    -t|--token)
      [ $# -ge 2 ] || die "$1 needs a value"
      TOKEN="$2"
      shift 2
      ;;
    --token=*)
      TOKEN="${1#*=}"
      shift
      ;;
    --install-docker)
      INSTALL_DOCKER=1
      shift
      ;;
    --with-caddy)
      MODE="caddy"
      shift
      ;;
    --no-caddy|--external-proxy)
      MODE="external"
      shift
      ;;
    -h|--help)
      usage
      exit 0
      ;;
    -*)
      die "unknown option $1 (try --help)"
      ;;
    *)
      [ -z "$DOMAIN" ] || die "unexpected argument: $1"
      DOMAIN="$1"
      shift
      ;;
  esac
done

[ -n "$DOMAIN" ] || die "domain is required (use -d finance.example.com)"
if ! printf '%s' "$DOMAIN" | grep -Eq '^[A-Za-z0-9]([A-Za-z0-9.-]*[A-Za-z0-9])?$'; then
  die "invalid domain: $DOMAIN"
fi

existing_token=""
if [ -f "$ENV_FILE" ]; then
  while IFS= read -r line || [ -n "$line" ]; do
    line="${line%$'\r'}"
    case "$line" in
      FINMGMT_SERVER_TOKEN=*) existing_token="${line#FINMGMT_SERVER_TOKEN=}" ;;
    esac
  done < "$ENV_FILE"
fi
[ -n "$TOKEN" ] || TOKEN="$existing_token"
if [ -z "$TOKEN" ]; then
  if command -v openssl >/dev/null 2>&1; then
    TOKEN="$(openssl rand -hex 32)"
  elif [ -r /dev/urandom ]; then
    TOKEN="$(head -c 32 /dev/urandom | od -An -tx1 | tr -d ' \n')"
  else
    die "could not generate a token (install openssl or pass -t TOKEN)"
  fi
fi
if [ -n "$(printf '%s' "$TOKEN" | LC_ALL=C tr -d 'A-Za-z0-9._~+=:/@,-')" ]; then
  die "token may only contain letters, digits and ._~+=:/@,-"
fi

if ! command -v docker >/dev/null 2>&1; then
  if [ "$INSTALL_DOCKER" -eq 1 ]; then
    [ "$(id -u)" -eq 0 ] || die "--install-docker requires running as root"
    command -v curl >/dev/null 2>&1 || die "curl is required to install Docker"
    echo "Installing Docker via https://get.docker.com ..."
    curl -fsSL https://get.docker.com | sh
    if command -v systemctl >/dev/null 2>&1; then
      systemctl enable --now docker
    fi
  else
    die "Docker is not installed. Re-run with --install-docker, or install Docker + the Compose plugin first."
  fi
fi
if ! docker info >/dev/null 2>&1; then
  die "cannot talk to the Docker daemon (run this script with sudo, or join the docker group and re-login)"
fi
if ! docker compose version >/dev/null 2>&1; then
  die "Docker Compose plugin (docker compose) is missing; install docker-compose-plugin or use --install-docker"
fi

umask 077
tmp_env="$(mktemp "${ENV_FILE}.XXXXXX")"
{
  printf 'FINMGMT_DOMAIN=%s\n' "$DOMAIN"
  printf 'FINMGMT_SERVER_TOKEN=%s\n' "$TOKEN"
} > "$tmp_env"
chmod 600 "$tmp_env"
mv "$tmp_env" "$ENV_FILE"

ports_busy() {
  local listening=""
  if command -v ss >/dev/null 2>&1; then
    listening="$(ss -H -ltn 2>/dev/null || ss -ltn 2>/dev/null || true)"
  elif command -v netstat >/dev/null 2>&1; then
    listening="$(netstat -ltn 2>/dev/null || true)"
  fi
  [ -n "$listening" ] || return 1
  printf '%s\n' "$listening" | awk '{print $4}' | grep -Eq ':(80|443)$'
}

if [ "$MODE" = "auto" ]; then
  if ports_busy; then
    MODE="external"
    echo "Port 80 or 443 is already in use by another service; skipping bundled Caddy."
    echo "finmgmt will listen on 127.0.0.1:8787 for your existing reverse proxy."
  else
    MODE="caddy"
  fi
fi

COMPOSE_FILES=(-f deploy/docker-compose.yml)
if [ "$MODE" = "caddy" ]; then
  COMPOSE_FILES+=(-f deploy/docker-compose.caddy.yml)
fi
compose() {
  docker compose "${COMPOSE_FILES[@]}" --env-file deploy/.env "$@"
}
COMPOSE_HINT="deploy/docker-compose.yml"
if [ "$MODE" = "caddy" ]; then
  COMPOSE_HINT="deploy/docker-compose.yml -f deploy/docker-compose.caddy.yml"
fi

cd "$ROOT"
if [ "$MODE" = "caddy" ]; then
  echo "Starting finmgmt + Caddy for https://$DOMAIN ..."
else
  echo "Starting finmgmt on 127.0.0.1:8787 (external reverse proxy mode) ..."
fi
compose up -d --build --remove-orphans
compose ps

if command -v curl >/dev/null 2>&1; then
  if [ "$MODE" = "caddy" ]; then
    health_url="https://$DOMAIN/healthz"
    echo "Waiting for $health_url (TLS certificate issuance can take a few seconds)..."
    tries=30
  else
    health_url="http://127.0.0.1:8787/healthz"
    echo "Waiting for $health_url ..."
    tries=15
  fi
  healthy=0
  i=0
  while [ "$i" -lt "$tries" ]; do
    if curl -fsS --max-time 3 "$health_url" >/dev/null 2>&1; then
      healthy=1
      break
    fi
    i=$((i + 1))
    sleep 2
  done
  if [ "$healthy" -eq 1 ]; then
    echo "Server is healthy at $health_url"
  else
    echo "Server is up, but $health_url is not reachable yet."
    echo "Logs: sudo docker compose -f $COMPOSE_HINT --env-file deploy/.env logs -f"
  fi
fi

if [ "$MODE" = "external" ]; then
  cat <<EOF

Reverse proxy needed
--------------------
Port 80/443 is owned by an existing service. Add a virtual host for $DOMAIN
that forwards to http://127.0.0.1:8787 in that service and reload it.

Caddy example:
  $DOMAIN {
      reverse_proxy 127.0.0.1:8787
  }

nginx example (obtain a certificate with certbot):
  server {
      listen 443 ssl;
      server_name $DOMAIN;
      # ssl_certificate ...; ssl_certificate_key ...;
      location / {
          proxy_pass http://127.0.0.1:8787;
          proxy_set_header Host \$host;
          proxy_set_header X-Forwarded-Proto \$scheme;
      }
  }
EOF
fi

cat <<EOF

Done.

Mode:      $([ "$MODE" = "caddy" ] && echo "bundled Caddy" || echo "external reverse proxy on 127.0.0.1:8787")
Dashboard: https://$DOMAIN
MCP:       https://$DOMAIN/mcp (Bearer token, read-only)
Token:     $TOKEN
Saved in:  $ENV_FILE (mode 600)

Connect this computer:
  finmgmt sync setup -url https://$DOMAIN -token '$TOKEN' -device laptop
  finmgmt sync push
  finmgmt sync status

Useful commands:
  sudo docker compose -f $COMPOSE_HINT --env-file deploy/.env logs -f
  sudo docker compose -f $COMPOSE_HINT --env-file deploy/.env restart
  sudo docker compose -f $COMPOSE_HINT --env-file deploy/.env down
EOF
