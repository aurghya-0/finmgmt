#!/usr/bin/env bash
# One-command VPS setup for finmgmt using Docker Compose.
#
#   sudo bash deploy/docker-setup.sh -d finance.example.com [--install-docker]
#
# - checks Docker/Compose (optionally installs Docker via get.docker.com)
# - generates a server token in deploy/.env (mode 600) if needed
# - bundles Caddy when ports 80/443 are free; if they are already in use by
#   another service, skips bundled Caddy and binds finmgmt to a free loopback
#   port (default 8787, auto-incremented if busy)
# - when an existing Caddy owns 80/443, adds a managed site block for DOMAIN
#   that proxies to finmgmt and reloads Caddy (use --manual-proxy to skip)
# - builds and starts the stack and waits for /healthz
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
ROOT="$(cd "$SCRIPT_DIR/.." && pwd)"
ENV_FILE="$SCRIPT_DIR/.env"
DOMAIN=""
TOKEN=""
PORT=""
INSTALL_DOCKER=0
MODE="auto"
MANUAL_PROXY=0
PROXY_DONE=0

usage() {
  cat <<'USAGE'
Usage: sudo bash deploy/docker-setup.sh -d DOMAIN [options]

Options:
  -d, --domain DOMAIN      Public domain pointed at this VPS (required, e.g. finance.example.com)
  -t, --token TOKEN        Server token (default: reuse deploy/.env or generate one)
  -p, --port PORT          Loopback host port for finmgmt (default: 8787, or reuse deploy/.env;
                           if unset and busy, picks the next free port 8788-8797)
      --install-docker     Install Docker first if it is missing (Linux, get.docker.com)
      --with-caddy         Always bundle Caddy (ports 80/443 must be free)
      --no-caddy           Never bundle Caddy; expose finmgmt on 127.0.0.1:PORT for an existing reverse proxy
      --manual-proxy       Do not modify an existing Caddy config; only print proxy instructions
  -h, --help               Show this help

The script writes deploy/.env (owner-only), then builds and starts the stack.
It bundles Caddy automatically when ports 80/443 are free; otherwise it runs
only finmgmt on 127.0.0.1:PORT. If the service on 80/443 is a host or
bind-mounted Docker Caddy, a managed site block is added automatically and
Caddy is reloaded. Use --manual-proxy to skip that and configure it yourself.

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
    -p|--port)
      [ $# -ge 2 ] || die "$1 needs a value"
      PORT="$2"
      shift 2
      ;;
    --port=*)
      PORT="${1#*=}"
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
    --manual-proxy|--no-auto-proxy)
      MANUAL_PROXY=1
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
existing_port=""
if [ -f "$ENV_FILE" ]; then
  while IFS= read -r line || [ -n "$line" ]; do
    line="${line%$'\r'}"
    case "$line" in
      FINMGMT_SERVER_TOKEN=*) existing_token="${line#FINMGMT_SERVER_TOKEN=}" ;;
      FINMGMT_PORT=*) existing_port="${line#FINMGMT_PORT=}" ;;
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

listening_ports() {
  if command -v ss >/dev/null 2>&1; then
    ss -H -ltn 2>/dev/null || ss -ltn 2>/dev/null || true
  elif command -v netstat >/dev/null 2>&1; then
    netstat -ltn 2>/dev/null || true
  fi
}

port_in_use() {
  local port="$1" listening
  listening="$(listening_ports)"
  [ -n "$listening" ] || return 1
  printf '%s\n' "$listening" | awk '{print $4}' | grep -Eq ":${port}$"
}

ports_busy() {
  port_in_use 80 || port_in_use 443
}

validate_port() {
  case "$1" in
    ''|*[!0-9]*) die "invalid port: $1" ;;
  esac
  if [ "$1" -lt 1 ] || [ "$1" -gt 65535 ]; then
    die "invalid port: $1"
  fi
}

if [ -n "$PORT" ]; then
  validate_port "$PORT"
elif [ -n "$existing_port" ]; then
  validate_port "$existing_port"
  PORT="$existing_port"
else
  candidate=8787
  while [ "$candidate" -le 8797 ]; do
    if ! port_in_use "$candidate"; then
      PORT="$candidate"
      break
    fi
    candidate=$((candidate + 1))
  done
  [ -n "$PORT" ] || die "could not find a free loopback port in 8787-8797; pass --port PORT"
  if [ "$PORT" != "8787" ]; then
    echo "Port 8787 is already in use; using loopback port $PORT for finmgmt."
  fi
fi

umask 077
tmp_env="$(mktemp "${ENV_FILE}.XXXXXX")"
{
  printf 'FINMGMT_DOMAIN=%s\n' "$DOMAIN"
  printf 'FINMGMT_SERVER_TOKEN=%s\n' "$TOKEN"
  printf 'FINMGMT_PORT=%s\n' "$PORT"
} > "$tmp_env"
chmod 600 "$tmp_env"
mv "$tmp_env" "$ENV_FILE"
umask 022

# ---------- existing Caddy auto-configuration ----------

host_caddy_pid() {
  ps -eo pid=,comm= 2>/dev/null | awk '$2=="caddy"{print $1; exit}'
}

find_caddy_host_bin() {
  if [ -n "${FINMGMT_CADDY_BIN:-}" ] && [ -x "${FINMGMT_CADDY_BIN}" ]; then
    printf '%s\n' "$FINMGMT_CADDY_BIN"
    return 0
  fi
  if command -v caddy >/dev/null 2>&1; then
    command -v caddy
    return 0
  fi
  for p in /usr/bin/caddy /usr/local/bin/caddy; do
    if [ -x "$p" ]; then
      printf '%s\n' "$p"
      return 0
    fi
  done
  return 1
}

extract_config_path() {
  local prev="" tok
  for tok in $1; do
    case "$tok" in
      --config=*|-config=*) printf '%s\n' "${tok#*=}"; return 0 ;;
    esac
    if [ "$prev" = "--config" ] || [ "$prev" = "-config" ]; then
      printf '%s\n' "$tok"
      return 0
    fi
    prev="$tok"
  done
  return 1
}

find_host_caddy_config() {
  if [ -n "${FINMGMT_CADDYFILE:-}" ]; then
    printf '%s\n' "$FINMGMT_CADDYFILE"
    return 0
  fi
  local pid args cfg
  for pid in $(ps -eo pid=,comm= 2>/dev/null | awk '$2=="caddy"{print $1}'); do
    args="$(ps -p "$pid" -o args= 2>/dev/null || true)"
    if cfg="$(extract_config_path "$args")"; then
      printf '%s\n' "$cfg"
      return 0
    fi
  done
  if [ -f /etc/caddy/Caddyfile ]; then
    printf '/etc/caddy/Caddyfile\n'
    return 0
  fi
  return 1
}

docker_caddy_container() {
  local line name image ports
  while IFS='|' read -r name image ports; do
    [ -n "$name" ] || continue
    case "$ports" in
      *:80-\>*|*:443-\>*) ;;
      *) continue ;;
    esac
    case "$(printf '%s' "$image" | tr '[:upper:]' '[:lower:]')" in
      *caddy*)
        printf '%s\n' "$name"
        return 0
        ;;
    esac
  done < <(docker ps --format '{{.Names}}|{{.Image}}|{{.Ports}}' 2>/dev/null || true)
  return 1
}

docker_caddy_config() {
  local container="$1" mounts type src dest
  mounts="$(docker inspect -f '{{range .Mounts}}{{.Type}}|{{.Source}}|{{.Destination}}{{"\n"}}{{end}}' "$container" 2>/dev/null || true)"
  while IFS='|' read -r type src dest; do
    [ "$type" = "bind" ] || continue
    case "$dest" in
      /etc/caddy/Caddyfile)
        if [ -f "$src" ]; then
          printf '%s\n' "$src"
          return 0
        fi
        ;;
      /etc/caddy)
        if [ -f "$src/Caddyfile" ]; then
          printf '%s\n' "$src/Caddyfile"
          return 0
        fi
        ;;
    esac
  done <<< "$mounts"
  return 1
}

write_caddy_candidate() {
  local cfg="$1" tmp="$2"
  if [ -f "$cfg" ]; then
    awk '
      /^# BEGIN finmgmt managed block$/ {skip=1; next}
      /^# END finmgmt managed block$/ {skip=0; next}
      !skip {print}
    ' "$cfg" > "$tmp"
  else
    : > "$tmp"
  fi
  if [ -s "$tmp" ]; then
    printf '\n' >> "$tmp"
  fi
  {
    printf '# BEGIN finmgmt managed block\n'
    printf '%s {\n' "$DOMAIN"
    printf '    reverse_proxy 127.0.0.1:%s\n' "$PORT"
    printf '}\n'
    printf '# END finmgmt managed block\n'
  } >> "$tmp"
}

reload_host_caddy() {
  local cfg="$1" caddy_bin="$2"
  if command -v systemctl >/dev/null 2>&1 && systemctl is-active --quiet caddy 2>/dev/null; then
    if systemctl reload caddy 2>/dev/null; then
      return 0
    fi
    if systemctl restart caddy 2>/dev/null; then
      return 0
    fi
  fi
  if [ -n "$caddy_bin" ] && "$caddy_bin" reload --config "$cfg" --adapter caddyfile >/dev/null 2>&1; then
    return 0
  fi
  return 1
}

configure_host_caddy() {
  local cfg="$1" caddy_bin="$2" dir tmp backup validation
  dir="$(dirname "$cfg")"
  if [ ! -d "$dir" ]; then
    echo "Caddy config directory $dir does not exist." >&2
    return 1
  fi
  tmp="$(mktemp "$dir/.finmgmt-Caddyfile.XXXXXX")" || return 1
  write_caddy_candidate "$cfg" "$tmp"
  if ! validation="$("$caddy_bin" validate --config "$tmp" --adapter caddyfile 2>&1)"; then
    printf '%s\n' "$validation" >&2
    rm -f "$tmp"
    return 1
  fi
  backup="${cfg}.finmgmt.bak"
  if [ -f "$cfg" ]; then
    cp -p "$cfg" "$backup"
    cat "$tmp" > "$cfg"
  else
    if ! install -m 644 "$tmp" "$cfg" 2>/dev/null; then
      cp "$tmp" "$cfg"
      chmod 644 "$cfg"
    fi
  fi
  rm -f "$tmp"
  if ! reload_host_caddy "$cfg" "$caddy_bin"; then
    if [ -f "$backup" ]; then
      cat "$backup" > "$cfg"
      reload_host_caddy "$cfg" "$caddy_bin" >/dev/null 2>&1 || true
    else
      rm -f "$cfg"
    fi
    echo "Could not reload Caddy after updating $cfg; original config restored." >&2
    return 1
  fi
  echo "Added site block for $DOMAIN -> 127.0.0.1:$PORT in $cfg (backup: $backup) and reloaded Caddy."
  return 0
}

configure_docker_caddy() {
  local container="$1" cfg="$2" dir tmp backup
  dir="$(dirname "$cfg")"
  tmp="$(mktemp "$dir/.finmgmt-Caddyfile.XXXXXX")" || return 1
  write_caddy_candidate "$cfg" "$tmp"
  backup="${cfg}.finmgmt.bak"
  if [ -f "$cfg" ]; then
    cp -p "$cfg" "$backup"
    cat "$tmp" > "$cfg"
  else
    if ! install -m 644 "$tmp" "$cfg" 2>/dev/null; then
      cp "$tmp" "$cfg"
      chmod 644 "$cfg"
    fi
  fi
  rm -f "$tmp"
  if ! docker exec "$container" caddy validate --config /etc/caddy/Caddyfile --adapter caddyfile >/dev/null 2>&1; then
    echo "Caddy validation failed inside container $container; restoring config." >&2
    docker exec "$container" caddy validate --config /etc/caddy/Caddyfile --adapter caddyfile >&2 || true
    if [ -f "$backup" ]; then
      cat "$backup" > "$cfg"
    fi
    return 1
  fi
  if ! docker exec "$container" caddy reload --config /etc/caddy/Caddyfile --adapter caddyfile >/dev/null 2>&1; then
    echo "Could not reload Caddy inside container $container; restoring config." >&2
    if [ -f "$backup" ]; then
      cat "$backup" > "$cfg"
    fi
    return 1
  fi
  echo "Added site block for $DOMAIN -> 127.0.0.1:$PORT in Docker Caddy container $container (host file $cfg)."
  return 0
}

configure_existing_proxy() {
  local cfg caddy_bin container
  if [ -n "${FINMGMT_CADDYFILE:-}" ] || [ -n "$(host_caddy_pid)" ] || { command -v systemctl >/dev/null 2>&1 && systemctl is-active --quiet caddy 2>/dev/null; }; then
    if ! cfg="$(find_host_caddy_config)"; then
      echo "Found host Caddy but could not locate its Caddyfile; set FINMGMT_CADDYFILE=/path/to/Caddyfile." >&2
      return 1
    fi
    case "$cfg" in
      *.json|*.JSON)
        echo "Host Caddy uses JSON config $cfg; not modifying it automatically." >&2
        return 1
        ;;
    esac
    if ! caddy_bin="$(find_caddy_host_bin)"; then
      echo "Found host Caddy but not the caddy binary." >&2
      return 1
    fi
    configure_host_caddy "$cfg" "$caddy_bin"
    return $?
  fi
  if container="$(docker_caddy_container)"; then
    if ! cfg="$(docker_caddy_config "$container")"; then
      echo "Caddy runs in container $container, but its Caddyfile is not bind-mounted from the host." >&2
      return 1
    fi
    configure_docker_caddy "$container" "$cfg"
    return $?
  fi
  return 1
}

if [ "$MODE" = "auto" ]; then
  if ports_busy; then
    MODE="external"
    echo "Port 80 or 443 is already in use by another service; skipping bundled Caddy."
    echo "finmgmt will listen on 127.0.0.1:$PORT for your existing reverse proxy."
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

wait_health() {
  local url="$1" tries="$2" i=0
  if ! command -v curl >/dev/null 2>&1; then
    return 0
  fi
  echo "Waiting for $url ..."
  while [ "$i" -lt "$tries" ]; do
    if curl -fsS --max-time 3 "$url" >/dev/null 2>&1; then
      echo "Server is healthy at $url"
      return 0
    fi
    i=$((i + 1))
    sleep 2
  done
  echo "Server is up, but $url is not reachable yet."
  return 1
}

print_manual_proxy() {
  cat <<EOF

Reverse proxy needed
--------------------
Port 80/443 is owned by an existing service. Add a virtual host for $DOMAIN
that forwards to http://127.0.0.1:$PORT in that service and reload it.

Caddy example:
  $DOMAIN {
      reverse_proxy 127.0.0.1:$PORT
  }

nginx example (obtain a certificate with certbot):
  server {
      listen 443 ssl;
      server_name $DOMAIN;
      # ssl_certificate ...; ssl_certificate_key ...;
      location / {
          proxy_pass http://127.0.0.1:$PORT;
          proxy_set_header Host \$host;
          proxy_set_header X-Forwarded-Proto \$scheme;
      }
  }
EOF
}

cd "$ROOT"
if [ "$MODE" = "caddy" ]; then
  echo "Starting finmgmt + Caddy for https://$DOMAIN ..."
else
  echo "Starting finmgmt on 127.0.0.1:$PORT (external reverse proxy mode) ..."
fi
compose up -d --build --remove-orphans
compose ps

if [ "$MODE" = "caddy" ]; then
  if ! wait_health "https://$DOMAIN/healthz" 30; then
    echo "Logs: sudo docker compose -f $COMPOSE_HINT --env-file deploy/.env logs -f"
  fi
else
  if ! wait_health "http://127.0.0.1:$PORT/healthz" 15; then
    echo "Logs: sudo docker compose -f $COMPOSE_HINT --env-file deploy/.env logs -f"
  fi
  if [ "$MANUAL_PROXY" -eq 0 ]; then
    echo "Checking for an existing Caddy to configure automatically..."
    if configure_existing_proxy; then
      PROXY_DONE=1
      wait_health "https://$DOMAIN/healthz" 30 || true
    fi
  fi
  if [ "$PROXY_DONE" -eq 0 ]; then
    print_manual_proxy
  fi
fi

if [ "$MODE" = "caddy" ]; then
  MODE_DESC="bundled Caddy"
elif [ "$PROXY_DONE" -eq 1 ]; then
  MODE_DESC="existing Caddy configured automatically (127.0.0.1:$PORT)"
else
  MODE_DESC="external reverse proxy on 127.0.0.1:$PORT"
fi

cat <<EOF

Done.

Mode:      $MODE_DESC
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
