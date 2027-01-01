#!/usr/bin/env bash
# One-command VPS setup for finmgmt using Docker Compose and Caddy.
#
#   sudo bash deploy/docker-setup.sh -d finance.example.com [--install-docker]
#
# - checks Docker/Compose (optionally installs Docker via get.docker.com)
# - generates a server token in deploy/.env (mode 600) if needed
# - builds and starts finmgmt + Caddy with automatic HTTPS
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
ROOT="$(cd "$SCRIPT_DIR/.." && pwd)"
ENV_FILE="$SCRIPT_DIR/.env"
DOMAIN=""
TOKEN=""
INSTALL_DOCKER=0

usage() {
  cat <<'USAGE'
Usage: sudo bash deploy/docker-setup.sh -d DOMAIN [options]

Options:
  -d, --domain DOMAIN      Public domain pointed at this VPS (required, e.g. finance.example.com)
  -t, --token TOKEN        Server token (default: reuse deploy/.env or generate one)
      --install-docker     Install Docker first if it is missing (Linux, get.docker.com)
  -h, --help               Show this help

The script writes deploy/.env (owner-only), then runs:
  docker compose -f deploy/docker-compose.yml --env-file deploy/.env up -d --build

Prerequisites:
  - DNS A/AAAA record for DOMAIN pointing at this VPS
  - ports 22, 80 and 443 open in the firewall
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
if ! printf '%s' "$DOMAIN" | grep -Eq '^[A-Za-z0-9][A-Za-z0-9.-]*[A-Za-z0-9]$'; then
  die "invalid domain: $DOMAIN"
fi

read_env() {
  [ -f "$ENV_FILE" ] || return 0
  while IFS= read -r line || [ -n "$line" ]; do
    line="${line%$'\r'}"
    case "$line" in
      FINMGMT_DOMAIN=*) existing_domain="${line#FINMGMT_DOMAIN=}" ;;
      FINMGMT_SERVER_TOKEN=*) existing_token="${line#FINMGMT_SERVER_TOKEN=}" ;;
    esac
  done < "$ENV_FILE"
}

existing_domain=""
existing_token=""
read_env
[ -n "$DOMAIN" ] || DOMAIN="$existing_domain"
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
if printf '%s' "$TOKEN" | grep -Eq '[[:space:]#"'\''\\]'; then
  die "token must not contain whitespace, quotes, backslashes or '#'"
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

cd "$ROOT"
echo "Starting finmgmt and Caddy for https://$DOMAIN ..."
docker compose -f deploy/docker-compose.yml --env-file deploy/.env up -d --build
docker compose -f deploy/docker-compose.yml --env-file deploy/.env ps

if command -v curl >/dev/null 2>&1; then
  echo "Waiting for https://$DOMAIN/healthz (TLS certificate issuance can take a few seconds)..."
  healthy=0
  for _ in $(seq 1 30); do
    if curl -fsS --max-time 3 "https://$DOMAIN/healthz" >/dev/null 2>&1; then
      healthy=1
      break
    fi
    sleep 2
  done
  if [ "$healthy" -eq 1 ]; then
    echo "Server is healthy at https://$DOMAIN"
  else
    echo "Server is up, but https://$DOMAIN/healthz is not reachable yet."
    echo "Check DNS for $DOMAIN and logs: docker compose -f deploy/docker-compose.yml logs -f"
  fi
fi

cat <<EOF

Done.

Dashboard: https://$DOMAIN
MCP:       https://$DOMAIN/mcp (Bearer token, read-only)
Token:     $TOKEN
Saved in:  $ENV_FILE (mode 600)

Connect this computer:
  finmgmt sync setup -url https://$DOMAIN -token '$TOKEN' -device laptop
  finmgmt sync push
  finmgmt sync status

Useful commands:
  docker compose -f deploy/docker-compose.yml --env-file deploy/.env logs -f
  docker compose -f deploy/docker-compose.yml --env-file deploy/.env restart
  docker compose -f deploy/docker-compose.yml --env-file deploy/.env down
EOF
