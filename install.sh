#!/usr/bin/env bash
set -Eeuo pipefail

REPO_URL="${REPO_URL:-https://github.com/clawpai/CDT-ecs.git}"
INSTALL_DIR="${INSTALL_DIR:-${HOME}/ecs-controller}"
BRANCH="${BRANCH:-main}"
dir_specified=0
branch_specified=0
deploy_args=()

usage() {
    cat <<'EOF'
Usage: install.sh [--dir PATH] [--branch NAME] [--build | --no-build]

Clone or update ecs-controller, then deploy it as a single Docker container.
EOF
}

while [[ $# -gt 0 ]]; do
    case "$1" in
        --dir)
            [[ $# -ge 2 ]] || { echo "--dir requires a path." >&2; exit 2; }
            INSTALL_DIR="$2"
            dir_specified=1
            shift 2
            ;;
        --branch)
            [[ $# -ge 2 ]] || { echo "--branch requires a name." >&2; exit 2; }
            BRANCH="$2"
            branch_specified=1
            shift 2
            ;;
        --build|--no-build)
            deploy_args+=("$1")
            shift
            ;;
        -h|--help)
            usage
            exit 0
            ;;
        *)
            echo "Unknown option: $1" >&2
            usage >&2
            exit 2
            ;;
    esac
done

if [[ -z "$BRANCH" || "$BRANCH" == -* ]]; then
    echo "Invalid branch name: $BRANCH" >&2
    exit 2
fi
if [[ -z "$INSTALL_DIR" || "$INSTALL_DIR" == -* ]]; then
    echo "Invalid install directory: $INSTALL_DIR" >&2
    exit 2
fi
if [[ -z "$REPO_URL" || "$REPO_URL" == -* ]]; then
    echo "Invalid repository URL: $REPO_URL" >&2
    exit 2
fi

if ! command -v git >/dev/null 2>&1; then
    echo "Git is required." >&2
    exit 1
fi

update_repo() {
    local dir="$1"
    git -C "$dir" fetch origin -- "+refs/heads/$BRANCH:refs/remotes/origin/$BRANCH"
    if git -C "$dir" show-ref --verify --quiet "refs/heads/$BRANCH"; then
        git -C "$dir" checkout "$BRANCH" --
        git -C "$dir" merge --ff-only -- "origin/$BRANCH"
    else
        git -C "$dir" checkout -B "$BRANCH" "origin/$BRANCH" --
    fi
}

script_dir="$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)"
if [[ "$dir_specified" -eq 0 && -f "$script_dir/deploy.sh" && -d "$script_dir/.git" ]]; then
    project_dir="$script_dir"
    if [[ "$branch_specified" -eq 1 ]]; then
        update_repo "$project_dir"
    fi
elif [[ -d "$INSTALL_DIR/.git" ]]; then
    project_dir="$INSTALL_DIR"
    update_repo "$project_dir"
else
    if [[ -e "$INSTALL_DIR" ]]; then
        echo "Install directory exists but is not a Git repository: $INSTALL_DIR" >&2
        exit 1
    fi
    git clone --depth 1 --branch "$BRANCH" -- "$REPO_URL" "$INSTALL_DIR"
    project_dir="$INSTALL_DIR"
fi

if ! command -v docker >/dev/null 2>&1; then
    echo "Docker is required." >&2
    exit 1
fi

cd "$project_dir"
exec ./deploy.sh ${deploy_args[@]+"${deploy_args[@]}"}
