#!/usr/bin/env bash
set -Eeuo pipefail

SCRIPT_DIR="$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)"
cd "$SCRIPT_DIR"

compose_project="$(basename "$SCRIPT_DIR" | tr '[:upper:]' '[:lower:]' | sed -e 's/[^a-z0-9_-]//g' -e 's/^[^a-z0-9]*//')"
compose_project="${compose_project:-ecs-controller}"
export COMPOSE_PROJECT_NAME="${COMPOSE_PROJECT_NAME:-${ECS_COMPOSE_PROJECT_NAME:-$compose_project}}"
export ECS_COMPOSE_PROJECT_NAME="$COMPOSE_PROJECT_NAME"
if git -C "$SCRIPT_DIR" rev-parse --verify HEAD >/dev/null 2>&1; then
    export ECS_COMMIT="$(git -C "$SCRIPT_DIR" rev-parse HEAD)"
    export ECS_VERSION="${ECS_VERSION:-$(git -C "$SCRIPT_DIR" rev-parse --short=8 HEAD)}"
    export ECS_BUILD_DATE="$(git -C "$SCRIPT_DIR" show -s --format=%cI HEAD)"
fi
export ECS_IMAGE="${ECS_IMAGE:-ghcr.io/clawpai/cdt-ecs:latest}"
export ECS_DEPLOY_MODE="${ECS_DEPLOY_MODE:-deploy-script}"

usage() {
    cat <<'EOF'
Usage: ./deploy.sh [--build | --no-build]

Deploy or upgrade ecs-controller using a single Docker image, preserving controller_data.

Options:
  --build          Build the Docker image locally from source before starting.
  --no-build       Pull and use the prebuilt Docker image (default).
  -h, --help       Show this help.

Environment:
  ECS_IMAGE                  Docker image reference (default: ghcr.io/clawpai/cdt-ecs:latest)
  ECS_BIND_HOST              Host bind address (default: 0.0.0.0)
  ECS_PORT                   Host port (default: 43211)
  ECS_COOKIE_SECURE          Set to 1 behind HTTPS (default: 0)
  ECS_TRUSTED_PROXIES        Comma-separated trusted proxy CIDRs/IPs
  ECS_MONITOR_INTERVAL       Background monitor poll interval in seconds (default: 60, min: 30)
  ECS_DEPLOY_MODE            Deployment hint for upgrade guide (default: deploy-script)
  ECS_DISABLE_RELEASE_CHECK  Set to 1 to disable read-only GHCR release check (default: 0)
  ECS_SETUP_TOKEN            One-time token used during first-run initialization
  TZ                         Container timezone (default: Asia/Shanghai)
EOF
}

build_local=0
case "${1:-}" in
    ""|--no-build) build_local=0 ;;
    --build) build_local=1 ;;
    --help|-h) usage; exit 0 ;;
    *) echo "Unknown option: $1" >&2; usage >&2; exit 2 ;;
esac

if ! command -v docker >/dev/null 2>&1; then
    echo "Docker is not installed or not available in PATH." >&2
    exit 1
fi

compose_cmd=()
if docker compose version >/dev/null 2>&1; then
    compose_cmd=(docker compose)
elif command -v docker-compose >/dev/null 2>&1 && docker-compose version >/dev/null 2>&1; then
    compose_cmd=(docker-compose)
else
    echo "Docker Compose is not available. Install the Docker Compose plugin." >&2
    exit 1
fi

if ! docker info >/dev/null 2>&1; then
    echo "Docker is not running." >&2
    exit 1
fi

generated_token=0
# Preserve the current token when redeploying this same Compose project.
# Do not copy credentials from an unrelated container with a matching name.
if [[ -z "${ECS_SETUP_TOKEN:-}" ]]; then
    existing_project="$(docker inspect --format '{{index .Config.Labels "com.docker.compose.project"}}' ecs-controller 2>/dev/null || true)"
    if [[ "$existing_project" == "${COMPOSE_PROJECT_NAME:-$ECS_COMPOSE_PROJECT_NAME}" ]]; then
        existing_environment="$(docker inspect --format '{{range .Config.Env}}{{println .}}{{end}}' ecs-controller 2>/dev/null || true)"
        while IFS= read -r entry; do
            case "$entry" in ECS_SETUP_TOKEN=*) ECS_SETUP_TOKEN="${entry#ECS_SETUP_TOKEN=}"; export ECS_SETUP_TOKEN; break ;; esac
        done <<< "$existing_environment"
        unset existing_environment entry
    fi
fi
if [[ -z "${ECS_SETUP_TOKEN:-}" ]]; then
    if command -v openssl >/dev/null 2>&1; then
        ECS_SETUP_TOKEN="$(openssl rand -hex 16)"
    else
        ECS_SETUP_TOKEN="$(od -An -N16 -tx1 /dev/urandom | tr -d ' \n')"
    fi
    export ECS_SETUP_TOKEN
    generated_token=1
fi

if [[ "$build_local" -eq 1 ]]; then
    echo "Building ecs-controller image locally..."
    "${compose_cmd[@]}" build
    echo "Starting ecs-controller..."
    "${compose_cmd[@]}" up -d --remove-orphans
else
    echo "Pulling prebuilt ecs-controller image ($ECS_IMAGE)..."
    "${compose_cmd[@]}" pull
    echo "Starting ecs-controller..."
    "${compose_cmd[@]}" up -d --no-build --remove-orphans
fi

container_name="$("${compose_cmd[@]}" ps -q ecs-controller)"
if [[ -z "$container_name" ]]; then
    echo "The ecs-controller container was not created." >&2
    exit 1
fi

health_state="starting"
for _ in {1..30}; do
    health_state="$(docker inspect --format '{{.State.Health.Status}}' "$container_name" 2>/dev/null || true)"
    if [[ "$health_state" == "healthy" ]]; then
        break
    fi
    if [[ "$health_state" == "unhealthy" || "$health_state" == "" ]]; then
        echo "Container health check failed: ${health_state:-unknown}" >&2
        "${compose_cmd[@]}" logs --tail=80 ecs-controller >&2 || true
        exit 1
    fi
    sleep 2
done

if [[ "$health_state" != "healthy" ]]; then
    echo "Timed out waiting for ecs-controller health check: $health_state" >&2
    "${compose_cmd[@]}" logs --tail=80 ecs-controller >&2 || true
    exit 1
fi

echo "ecs-controller is healthy."
echo "Open: http://${ECS_BIND_HOST:-0.0.0.0}:${ECS_PORT:-43211}"
if [[ "$generated_token" -eq 1 ]]; then
    echo "Setup token (only needed before initialization): $ECS_SETUP_TOKEN"
fi
