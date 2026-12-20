#!/bin/sh
set -eu

data_dir="${ECS_DATA_DIR:-/var/lib/ecs-controller}"
if [ -L "$data_dir" ]; then
    echo "Refusing to use symlinked data directory: $data_dir" >&2
    exit 1
fi

mkdir -p "$data_dir"
if [ -L "$data_dir" ]; then
    echo "Refusing to use symlinked data directory: $data_dir" >&2
    exit 1
fi
chown -h ecs-controller:ecs-controller "$data_dir"
chmod 0700 "$data_dir"

# Migrate legacy bind-mounted regular files safely without root symlink-following
# writes or recursive chown across untrusted paths.
if [ ! -L /migration-data ] \
    && [ ! -e "$data_dir/data.sqlite" ] && [ ! -L "$data_dir/data.sqlite" ] \
    && [ -f /migration-data/data.sqlite ] && [ ! -L /migration-data/data.sqlite ]; then
    su-exec ecs-controller:ecs-controller sh -eu -c 'umask 077; cat > "$1/data.sqlite"' sh "$data_dir" < /migration-data/data.sqlite
    for aux_name in data.sqlite-wal data.sqlite-shm .secret_encryption.key; do
        if [ ! -e "$data_dir/$aux_name" ] && [ ! -L "$data_dir/$aux_name" ] \
            && [ -f "/migration-data/$aux_name" ] && [ ! -L "/migration-data/$aux_name" ]; then
            su-exec ecs-controller:ecs-controller sh -eu -c 'umask 077; cat > "$1/$2"' sh "$data_dir" "$aux_name" < "/migration-data/$aux_name"
        fi
    done
fi

for state_file in "$data_dir/.secret_encryption.key" "$data_dir/data.sqlite" "$data_dir/data.sqlite-wal" "$data_dir/data.sqlite-shm" "$data_dir/data.sqlite-journal" "$data_dir/brand_logo" "$data_dir/brand-logo.png" "$data_dir/brand-logo.jpg" "$data_dir/brand-logo.webp" "$data_dir/brand-logo.gif"; do
    if [ -L "$state_file" ]; then
        echo "Refusing to start with symlinked state file: $state_file" >&2
        exit 1
    fi
    if [ -f "$state_file" ]; then
        chown -h ecs-controller:ecs-controller "$state_file"
        chmod 0600 "$state_file"
    fi
done

if [ -L "$data_dir/backups" ]; then
    echo "Refusing to start with symlinked backups directory: $data_dir/backups" >&2
    exit 1
fi
if [ -d "$data_dir/backups" ]; then
    chown -h ecs-controller:ecs-controller "$data_dir/backups"
    chmod 0700 "$data_dir/backups"
fi

if [ "$#" -eq 0 ]; then
    set -- /app/ecs-controller
fi

exec su-exec ecs-controller:ecs-controller "$@"
