package server

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/clawpai/CDT-ecs/internal/app"
	"github.com/clawpai/CDT-ecs/internal/cloud"
	"github.com/clawpai/CDT-ecs/internal/worker"
)

var (
	safeShellEmbedRe = regexp.MustCompile(`^[A-Za-z0-9._~:/\[\]%-]*$`)
	probeIfaceRe     = regexp.MustCompile(`^[A-Za-z0-9._:-]*$`)
)

func safeShellString(s string) string {
	s = strings.TrimSpace(s)
	if s == "" || !safeShellEmbedRe.MatchString(s) || strings.Contains(s, "'") || strings.Contains(s, "\n") || strings.Contains(s, "\r") {
		return ""
	}
	return s
}

func parseStrictNonNegFloat(raw any, maxVal float64) (float64, bool) {
	if raw == nil {
		return 0, false
	}
	var val float64
	switch v := raw.(type) {
	case float64:
		val = v
	case float32:
		val = float64(v)
	case int:
		val = float64(v)
	case int64:
		val = float64(v)
	case json.Number:
		f, err := v.Float64()
		if err != nil {
			return 0, false
		}
		val = f
	case string:
		s := strings.TrimSpace(v)
		if s == "" {
			return 0, false
		}
		lower := strings.ToLower(s)
		if strings.Contains(lower, "nan") || strings.Contains(lower, "inf") {
			return 0, false
		}
		f, err := strconv.ParseFloat(s, 64)
		if err != nil {
			return 0, false
		}
		val = f
	default:
		return 0, false
	}
	if math.IsNaN(val) || math.IsInf(val, 0) || val < 0 || (maxVal > 0 && val > maxVal) {
		return 0, false
	}
	return val, true
}

func sanitizeProbeHostname(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	var b strings.Builder
	for i := 0; i < len(raw) && b.Len() < 128; i++ {
		c := raw[i]
		if (c >= 'A' && c <= 'Z') || (c >= 'a' && c <= 'z') || (c >= '0' && c <= '9') || c == '.' || c == '-' || c == '_' {
			b.WriteByte(c)
		}
	}
	return b.String()
}

func (s *Server) handleProbeInstallScript(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")

	defaultEndpoint := ""
	defaultToken := ""
	if tok := bearerOrHeaderToken(r); tok != "" {
		ip := s.remoteIP(r)
		if s.countRate("token_fail:"+ip, time.Minute) < 20 {
			if probe, err := s.Store.GetProbeByToken(tok); err == nil && probe != nil {
				base := safeShellString(s.publicBaseURL(r))
				cleanTok := safeShellString(tok)
				if base != "" && cleanTok != "" {
					defaultEndpoint = strings.TrimRight(base, "/") + "/api/probe/report"
					defaultToken = cleanTok
				}
			} else {
				s.recordRate("token_fail:"+ip, time.Minute)
			}
		}
	}

	script := strings.NewReplacer(
		"__DEFAULT_ENDPOINT__", defaultEndpoint,
		"__DEFAULT_TOKEN__", defaultToken,
	).Replace(probeInstallScriptTemplate)

	_, _ = w.Write([]byte(script))
}

const probeInstallScriptTemplate = `#!/bin/sh
set -eu
PATH="/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin"
export PATH

ENDPOINT='__DEFAULT_ENDPOINT__'
TOKEN='__DEFAULT_TOKEN__'
IFACE=""
OFFSET_GB=""
UNINSTALL=0
KEEP_VNSTAT=0

while [ $# -gt 0 ]; do
  case "$1" in
    --endpoint) ENDPOINT="$2"; shift 2 ;;
    --token) TOKEN="$2"; shift 2 ;;
    --iface) IFACE="$2"; shift 2 ;;
    --offset) OFFSET_GB="$2"; shift 2 ;;
    --uninstall) UNINSTALL=1; shift ;;
    --keep-vnstat) KEEP_VNSTAT=1; shift ;;
    *) echo "Unknown argument: $1" >&2; exit 2 ;;
  esac
done

AGENT_BIN="/usr/local/bin/ecs-traffic-probe"
TICK_BIN="/usr/local/bin/ecs-traffic-probe-tick"
STATE_DIR="/var/lib/ecs-traffic-probe"
ENV_FILE="/etc/ecs-traffic-probe.env"
VNSTAT_BAK="/etc/vnstat.conf.ecsbkp"
RUN_LOCK_ROOT="/run/ecs-traffic-probe"
RUN_LOCK_DIR="${RUN_LOCK_ROOT}/lock"

wget_once() {
  if wget --help 2>&1 | grep -q -- '--tries'; then
    wget -q -O - -T 10 -t 1 "$@"
  else
    wget -q -O - -T 10 "$@"
  fi
}

http_get() {
  if command -v curl >/dev/null 2>&1; then
    curl -fsS -m 10 -H "Authorization: Bearer ${2}" "$1"
  elif command -v wget >/dev/null 2>&1; then
    wget_once --header="Authorization: Bearer ${2}" "$1"
  else
    return 127
  fi
}

http_post() {
  if command -v curl >/dev/null 2>&1; then
    if [ -n "${3:-}" ]; then
      curl -fsS -m 10 -X POST "$1" -H "Authorization: Bearer ${2}" -H "Content-Type: application/json" -d "$3"
    else
      curl -fsS -m 10 -X POST "$1" -H "Authorization: Bearer ${2}"
    fi
  elif command -v wget >/dev/null 2>&1; then
    if [ -n "${3:-}" ]; then
      wget_once --header="Authorization: Bearer ${2}" --header="Content-Type: application/json" --post-data="$3" "$1"
    else
      wget_once --header="Authorization: Bearer ${2}" --post-data="" "$1"
    fi
  else
    return 127
  fi
}

if [ "$UNINSTALL" -eq 1 ]; then
  if [ -f "$ENV_FILE" ]; then
    # shellcheck disable=SC1090
    . "$ENV_FILE" || true
  fi
  UNINSTALL_URL=""
  if [ -n "${PROBE_ENDPOINT:-}" ]; then
    UNINSTALL_URL=$(printf '%s' "$PROBE_ENDPOINT" | sed 's|/api/probe/report$|/api/probe/uninstall|')
  elif [ -n "$ENDPOINT" ]; then
    UNINSTALL_URL=$(printf '%s' "$ENDPOINT" | sed 's|/api/probe/report$|/api/probe/uninstall|')
  fi
  USE_TOK="${PROBE_TOKEN:-$TOKEN}"
  if [ -n "$UNINSTALL_URL" ] && [ -n "$USE_TOK" ]; then
    http_post "$UNINSTALL_URL" "$USE_TOK" "" >/dev/null 2>&1 || true
  fi

  # Remove probe executables first so no new tick can start during teardown.
  rm -f "$AGENT_BIN" "$TICK_BIN"

  VNSTAT_RESTART=0
  if command -v systemctl >/dev/null 2>&1 && [ -d /run/systemd/system ]; then
    systemctl disable --now ecs-traffic-probe.timer ecs-traffic-probe.service 2>/dev/null || true
    systemctl stop ecs-traffic-probe.timer ecs-traffic-probe.service 2>/dev/null || true
  fi
  rm -f /etc/systemd/system/ecs-traffic-probe.service /etc/systemd/system/ecs-traffic-probe.timer
  if [ "$KEEP_VNSTAT" -eq 0 ] && [ -f /etc/systemd/system/vnstat.service.d/ecs-tz.conf ]; then
    rm -f /etc/systemd/system/vnstat.service.d/ecs-tz.conf
    rmdir /etc/systemd/system/vnstat.service.d 2>/dev/null || true
    VNSTAT_RESTART=1
  fi
  if command -v systemctl >/dev/null 2>&1 && [ -d /run/systemd/system ]; then
    systemctl daemon-reload 2>/dev/null || true
  fi
  if [ -f /etc/local.d/ecs-traffic-probe.start ]; then
    rm -f /etc/local.d/ecs-traffic-probe.start
  fi
  if command -v crontab >/dev/null 2>&1; then
    (crontab -l 2>/dev/null | grep -v "ecs-traffic-probe" || true) | crontab - 2>/dev/null || true
  fi

  # Stop any in-flight probe tick before cleaning up state and lock directories.
  INFLIGHT_FOUND=0
  for _pfile in "$RUN_LOCK_DIR/pid" "$STATE_DIR/lock/pid"; do
    if [ -f "$_pfile" ]; then
      _pid=$(cat "$_pfile" 2>/dev/null || true)
      case "$_pid" in ''|*[!0-9]*) _pid="" ;; esac
      if [ -n "$_pid" ] && [ "$_pid" != "$$" ] && kill -0 "$_pid" 2>/dev/null; then
        kill "$_pid" 2>/dev/null || true
        INFLIGHT_FOUND=1
      fi
    fi
  done
  if command -v pkill >/dev/null 2>&1; then
    if pkill -f '/usr/local/bin/ecs-traffic-probe' 2>/dev/null; then
      INFLIGHT_FOUND=1
    fi
  fi
  if [ "$INFLIGHT_FOUND" -eq 1 ]; then
    sleep 1
  fi

  if [ "$KEEP_VNSTAT" -eq 0 ]; then
    if [ -f "$VNSTAT_BAK" ]; then
      mv -f "$VNSTAT_BAK" /etc/vnstat.conf || true
      VNSTAT_RESTART=1
    fi
    if [ -f /etc/conf.d/vnstatd ] && grep -Eq '^export TZ="(Asia/Shanghai|CST-8)"$' /etc/conf.d/vnstatd 2>/dev/null; then
      (grep -vE '^export TZ="(Asia/Shanghai|CST-8)"$' /etc/conf.d/vnstatd || true) > /etc/conf.d/vnstatd.tmp 2>/dev/null && mv -f /etc/conf.d/vnstatd.tmp /etc/conf.d/vnstatd || rm -f /etc/conf.d/vnstatd.tmp 2>/dev/null || true
      VNSTAT_RESTART=1
    fi
    if [ "$VNSTAT_RESTART" -eq 1 ]; then
      if command -v systemctl >/dev/null 2>&1 && [ -d /run/systemd/system ]; then
        systemctl restart vnstat 2>/dev/null || true
      elif command -v rc-service >/dev/null 2>&1; then
        rc-service vnstatd restart 2>/dev/null || true
      fi
    fi
  fi

  rm -rf "$RUN_LOCK_DIR" "$RUN_LOCK_DIR".stale.* "$STATE_DIR/lock" "$STATE_DIR/lock.stale.*" "$STATE_DIR" "$ENV_FILE"
  rmdir "$RUN_LOCK_ROOT" 2>/dev/null || true
  echo "ECS traffic probe uninstalled cleanly."
  exit 0
fi

if [ -z "$ENDPOINT" ] || [ -z "$TOKEN" ]; then
  echo "Usage: install.sh --endpoint <https://panel/api/probe/report> --token <ecsp_...> [--iface eth0] [--offset 0]" >&2
  exit 2
fi

BASE_URL=$(printf '%s' "$ENDPOINT" | sed 's|/api/probe/report$||')

# Ensure curl, tzdata, vnstat, and cron (on non-systemd hosts) are installed across Debian/Ubuntu, Alpine, RHEL/Alma/Rocky.
install_deps() {
  NEED_CURL=0; NEED_VNSTAT=0; NEED_TZ=0; NEED_CRON=0
  command -v curl >/dev/null 2>&1 || NEED_CURL=1
  command -v vnstat >/dev/null 2>&1 || NEED_VNSTAT=1
  [ -f /usr/share/zoneinfo/Asia/Shanghai ] || NEED_TZ=1
  if [ ! -d /run/systemd/system ] && ! command -v crontab >/dev/null 2>&1; then
    NEED_CRON=1
  fi
  if [ "$NEED_CURL" -eq 0 ] && [ "$NEED_VNSTAT" -eq 0 ] && [ "$NEED_TZ" -eq 0 ] && [ "$NEED_CRON" -eq 0 ]; then
    return 0
  fi
  if command -v apt-get >/dev/null 2>&1; then
    export DEBIAN_FRONTEND=noninteractive
    apt-get update -qq >/dev/null 2>&1 || true
    apt-get install -y -qq curl vnstat tzdata >/dev/null 2>&1 || true
    if [ "$NEED_CRON" -eq 1 ]; then
      apt-get install -y -qq cron >/dev/null 2>&1 || true
    fi
  elif command -v apk >/dev/null 2>&1; then
    apk add --no-cache curl vnstat tzdata >/dev/null 2>&1 || {
      sed -i 's/dl-cdn.alpinelinux.org/mirrors.aliyun.com/g' /etc/apk/repositories 2>/dev/null || true
      apk update >/dev/null 2>&1 || true
      apk add --no-cache curl vnstat tzdata >/dev/null 2>&1 || true
    }
    apk add --no-cache vnstat-openrc >/dev/null 2>&1 || true
    if [ "$NEED_CRON" -eq 1 ]; then
      apk add --no-cache busybox-suid >/dev/null 2>&1 || apk add --no-cache dcron >/dev/null 2>&1 || true
    fi
  elif command -v dnf >/dev/null 2>&1; then
    dnf install -y -q epel-release >/dev/null 2>&1 || true
    dnf install -y -q curl vnstat tzdata >/dev/null 2>&1 || true
    if [ "$NEED_CRON" -eq 1 ]; then
      dnf install -y -q cronie >/dev/null 2>&1 || true
    fi
  elif command -v yum >/dev/null 2>&1; then
    yum install -y -q epel-release >/dev/null 2>&1 || true
    yum install -y -q curl vnstat tzdata >/dev/null 2>&1 || true
    if [ "$NEED_CRON" -eq 1 ]; then
      yum install -y -q cronie >/dev/null 2>&1 || true
    fi
  fi
}
install_deps

if ! command -v curl >/dev/null 2>&1 && ! command -v wget >/dev/null 2>&1; then
  echo "ERROR: Neither curl nor wget is installed; cannot communicate with panel." >&2
  exit 1
fi

[ -f /usr/share/zoneinfo/Asia/Shanghai ] && PROBE_TZ="Asia/Shanghai" || PROBE_TZ="CST-8"

if [ -z "$IFACE" ]; then
  IFACE=$(ip route show 2>/dev/null | awk '/^default / {for(i=1;i<=NF;i++) if($i=="dev"){print $(i+1); exit}}' || true)
fi
if [ -z "$IFACE" ]; then
  IFACE=$(ip -6 route show 2>/dev/null | awk '/^default / {for(i=1;i<=NF;i++) if($i=="dev"){print $(i+1); exit}}' || true)
fi
if [ -z "$IFACE" ]; then
  IFACE=$(awk -F: 'NR>2 {gsub(/ /,"",$1); if($1!="lo" && $1!~"^(docker|br-|veth|virbr|tun|tap|wg|tailscale)"){print $1; exit}}' /proc/net/dev 2>/dev/null || true)
fi
CLEAN_IFACE=$(printf '%s' "$IFACE" | tr -dc 'A-Za-z0-9._:-')

# Configure vnstat for 1-minute SaveInterval and Beijing natural-month alignment (UseUTC 0 + TZ=Asia/Shanghai or CST-8).
if command -v vnstat >/dev/null 2>&1 && [ -f /etc/vnstat.conf ]; then
  if [ ! -f "$VNSTAT_BAK" ]; then
    cp -f /etc/vnstat.conf "$VNSTAT_BAK" 2>/dev/null || true
  fi
  if grep -q '^[#; ]*SaveInterval' /etc/vnstat.conf; then
    sed -i 's/^[#; ]*SaveInterval.*/SaveInterval 1/' /etc/vnstat.conf
  else
    echo "SaveInterval 1" >> /etc/vnstat.conf
  fi
  if grep -q '^[#; ]*UseUTC' /etc/vnstat.conf; then
    sed -i 's/^[#; ]*UseUTC.*/UseUTC 0/' /etc/vnstat.conf
  else
    echo "UseUTC 0" >> /etc/vnstat.conf
  fi
  if command -v systemctl >/dev/null 2>&1 && [ -d /run/systemd/system ]; then
    mkdir -p /etc/systemd/system/vnstat.service.d
    cat > /etc/systemd/system/vnstat.service.d/ecs-tz.conf <<TZEOF
[Service]
Environment="TZ=${PROBE_TZ}"
TZEOF
    systemctl daemon-reload 2>/dev/null || true
    systemctl enable --now vnstat 2>/dev/null || true
    systemctl restart vnstat 2>/dev/null || true
  elif command -v rc-service >/dev/null 2>&1; then
    if [ -d /etc/conf.d ]; then
      grep -Eq '^export TZ="(Asia/Shanghai|CST-8)"$' /etc/conf.d/vnstatd 2>/dev/null || printf 'export TZ="%s"\n' "$PROBE_TZ" >> /etc/conf.d/vnstatd
    fi
    rc-update add vnstatd default >/dev/null 2>&1 || true
    TZ="$PROBE_TZ" rc-service vnstatd restart >/dev/null 2>&1 || TZ="$PROBE_TZ" vnstatd -d >/dev/null 2>&1 || true
  else
    TZ="$PROBE_TZ" vnstatd -d >/dev/null 2>&1 || true
  fi
  if [ -n "$CLEAN_IFACE" ]; then
    vnstat --add -i "$CLEAN_IFACE" >/dev/null 2>&1 || vnstat -u -i "$CLEAN_IFACE" >/dev/null 2>&1 || true
  fi
fi

# Interactive or non-interactive cloud-reading offset calibration when --offset is omitted.
if [ -z "$OFFSET_GB" ]; then
  CFG_JSON=$(http_get "${BASE_URL}/api/probe/config" "$TOKEN" 2>/dev/null || true)
  RAW_API_GB=$(printf '%s' "$CFG_JSON" | sed -n 's/.*"api_gb":[[:space:]]*\([0-9.][0-9.]*[eE]*[+-]*[0-9]*\).*/\1/p')
  API_GB=$(printf '%s' "$RAW_API_GB" | awk '/^[0-9]+(\.[0-9]+)?([eE][+-]?[0-9]+)?$/ {printf "%.4f", $0+0}' 2>/dev/null || true)
  if [ -z "$API_GB" ]; then API_GB="0"; fi
  if [ -t 0 ] && [ -r /dev/tty ]; then
    printf "当前面板云端已记录流量约 %s GB，输入本月初始校准偏移 GB [回车默认 %s]: " "$API_GB" "$API_GB" > /dev/tty
    read -r USER_OFFSET < /dev/tty || USER_OFFSET=""
    OFFSET_GB="${USER_OFFSET:-$API_GB}"
  else
    # Non-interactive pipe (curl | sh): automatically inherit cloud baseline!
    OFFSET_GB="$API_GB"
  fi
fi

CLEAN_ENDPOINT=$(printf '%s' "$ENDPOINT" | tr -d "'\r\n ")
CLEAN_TOKEN=$(printf '%s' "$TOKEN" | tr -dc 'A-Za-z0-9._~-')
CLEAN_OFFSET=$(printf '%s' "$OFFSET_GB" | awk '/^[0-9]+(\.[0-9]+)?$/ {print $0}')

mkdir -p "$STATE_DIR"
chmod 700 "$STATE_DIR"
(umask 077; {
  printf "PROBE_ENDPOINT='%s'\n" "$CLEAN_ENDPOINT"
  printf "PROBE_TOKEN='%s'\n" "$CLEAN_TOKEN"
  printf "PROBE_IFACE='%s'\n" "$CLEAN_IFACE"
  printf "PROBE_INIT_OFFSET_GB='%s'\n" "$CLEAN_OFFSET"
} > "$ENV_FILE")
chmod 600 "$ENV_FILE"

cat > "$AGENT_BIN" <<'AGENT'
#!/bin/sh
set -eu
PATH="/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin"
export PATH
# shellcheck disable=SC1091
. /etc/ecs-traffic-probe.env

FAST_MODE=0
if [ "${1:-}" = "--fast" ]; then
  FAST_MODE=1
fi

STATE_DIR="/var/lib/ecs-traffic-probe"
STATE_FILE="/var/lib/ecs-traffic-probe/state"
RUN_LOCK_ROOT="/run/ecs-traffic-probe"
[ -f /usr/share/zoneinfo/Asia/Shanghai ] && PROBE_TZ="Asia/Shanghai" || PROBE_TZ="CST-8"
MONTH=$(TZ="$PROBE_TZ" date +%Y-%m)
NOW=$(date +%s)
case "$NOW" in ''|*[!0-9]*) NOW=0 ;; esac

mkdir -p "$STATE_DIR"
chmod 700 "$STATE_DIR"

# Prefer tmpfs-backed root-owned 0700 /run/ecs-traffic-probe/lock (reboot-safe), falling back to $STATE_DIR/lock.
if [ -d /run ] && [ -w /run ] && mkdir -p "$RUN_LOCK_ROOT" 2>/dev/null && chmod 700 "$RUN_LOCK_ROOT" 2>/dev/null; then
  LOCK_DIR="${RUN_LOCK_ROOT}/lock"
else
  LOCK_DIR="${STATE_DIR}/lock"
fi

write_lock_meta() {
  chmod 700 "$LOCK_DIR" 2>/dev/null || true
  if printf '%s\n' "$$" > "$LOCK_DIR/.pid.$$" 2>/dev/null; then
    mv -f "$LOCK_DIR/.pid.$$" "$LOCK_DIR/pid" 2>/dev/null || rm -f "$LOCK_DIR/.pid.$$" 2>/dev/null || true
  fi
  if printf '%s\n' "$NOW" > "$LOCK_DIR/.ts.$$" 2>/dev/null; then
    mv -f "$LOCK_DIR/.ts.$$" "$LOCK_DIR/ts" 2>/dev/null || rm -f "$LOCK_DIR/.ts.$$" 2>/dev/null || true
  fi
}

acquire_lock() {
  if mkdir "$LOCK_DIR" 2>/dev/null; then
    write_lock_meta
    return 0
  fi
  if [ ! -f "$LOCK_DIR/ts" ] && [ ! -f "$LOCK_DIR/pid" ]; then
    sleep 1
  fi
  LOCK_PID=$(cat "$LOCK_DIR/pid" 2>/dev/null || true)
  case "$LOCK_PID" in ''|*[!0-9]*) LOCK_PID="" ;; esac
  if [ "${#LOCK_PID}" -gt 10 ]; then LOCK_PID=""; fi
  LOCK_TS=$(cat "$LOCK_DIR/ts" 2>/dev/null || true)
  case "$LOCK_TS" in ''|*[!0-9]*) LOCK_TS=0 ;; esac
  if [ "${#LOCK_TS}" -gt 12 ]; then LOCK_TS=0; fi

  PID_ALIVE=0
  if [ -n "$LOCK_PID" ] && [ "$LOCK_PID" != "$$" ] && kill -0 "$LOCK_PID" 2>/dev/null; then
    PID_ALIVE=1
  fi

  STALE=0
  if [ "$LOCK_TS" -gt 0 ]; then
    if [ "$LOCK_TS" -gt "$NOW" ]; then
      if [ "$PID_ALIVE" -eq 0 ] || [ $(( LOCK_TS - NOW )) -ge 55 ]; then
        STALE=1
      fi
    elif [ $(( NOW - LOCK_TS )) -ge 55 ]; then
      STALE=1
    elif [ "$PID_ALIVE" -eq 0 ] && [ -n "$LOCK_PID" ]; then
      STALE=1
    fi
  else
    if [ -n "$(find "$LOCK_DIR" -maxdepth 0 -mmin +1 2>/dev/null || true)" ]; then
      STALE=1
    elif [ "$PID_ALIVE" -eq 0 ]; then
      if [ -n "$LOCK_PID" ]; then
        STALE=1
      else
        sleep 1
        LOCK_TS2=$(cat "$LOCK_DIR/ts" 2>/dev/null || true)
        case "$LOCK_TS2" in ''|*[!0-9]*) LOCK_TS2=0 ;; esac
        LOCK_PID2=$(cat "$LOCK_DIR/pid" 2>/dev/null || true)
        case "$LOCK_PID2" in ''|*[!0-9]*) LOCK_PID2="" ;; esac
        if [ "$LOCK_TS2" -eq 0 ] && { [ -z "$LOCK_PID2" ] || ! kill -0 "$LOCK_PID2" 2>/dev/null; }; then
          STALE=1
        fi
      fi
    fi
  fi

  if [ "$STALE" -eq 1 ]; then
    STALE_TMP="${LOCK_DIR}.stale.$$"
    if mv "$LOCK_DIR" "$STALE_TMP" 2>/dev/null; then
      rm -rf "$STALE_TMP" 2>/dev/null || true
    fi
    if mkdir "$LOCK_DIR" 2>/dev/null; then
      write_lock_meta
      return 0
    fi
  fi
  return 1
}

release_lock() {
  if [ "$(cat "$LOCK_DIR/pid" 2>/dev/null || true)" = "$$" ]; then
    rm -rf "$LOCK_DIR" 2>/dev/null || true
  fi
}

if ! acquire_lock; then
  exit 0
fi
trap 'release_lock' EXIT
trap 'exit 130' INT
trap 'exit 143' TERM

wget_once() {
  if wget --help 2>&1 | grep -q -- '--tries'; then
    wget -q -O - -T 10 -t 1 "$@"
  else
    wget -q -O - -T 10 "$@"
  fi
}

http_get() {
  if command -v curl >/dev/null 2>&1; then
    curl -fsS -m 10 -H "Authorization: Bearer ${2}" "$1"
  elif command -v wget >/dev/null 2>&1; then
    wget_once --header="Authorization: Bearer ${2}" "$1"
  else
    return 127
  fi
}

http_post() {
  if command -v curl >/dev/null 2>&1; then
    if [ -n "${3:-}" ]; then
      curl -fsS -m 10 -X POST "$1" -H "Authorization: Bearer ${2}" -H "Content-Type: application/json" -d "$3"
    else
      curl -fsS -m 10 -X POST "$1" -H "Authorization: Bearer ${2}"
    fi
  elif command -v wget >/dev/null 2>&1; then
    if [ -n "${3:-}" ]; then
      wget_once --header="Authorization: Bearer ${2}" --header="Content-Type: application/json" --post-data="$3" "$1"
    else
      wget_once --header="Authorization: Bearer ${2}" --post-data="" "$1"
    fi
  else
    return 127
  fi
}

IFACE="${PROBE_IFACE:-}"
if [ -z "$IFACE" ]; then
  IFACE=$(ip route show 2>/dev/null | awk '/^default / {for(i=1;i<=NF;i++) if($i=="dev"){print $(i+1); exit}}' || true)
fi
if [ -z "$IFACE" ]; then
  IFACE=$(ip -6 route show 2>/dev/null | awk '/^default / {for(i=1;i<=NF;i++) if($i=="dev"){print $(i+1); exit}}' || true)
fi
if [ -z "$IFACE" ]; then
  IFACE=$(awk -F: 'NR>2 {gsub(/ /,"",$1); if($1!="lo" && $1!~"^(docker|br-|veth|virbr|tun|tap|wg|tailscale)"){print $1; exit}}' /proc/net/dev 2>/dev/null || true)
fi

NET_PAIR=$(sed 's/:/: /' /proc/net/dev | awk -v dev="${IFACE}:" '$1 == dev {print $2, $10; exit}')
if [ -z "$NET_PAIR" ]; then
  exit 0
fi
CUR_RX=$(printf '%s' "$NET_PAIR" | awk '{print $1}')
CUR_TX=$(printf '%s' "$NET_PAIR" | awk '{print $2}')

PREV_MONTH=""
PREV_TS=0
PREV_RX=0
PREV_TX=0
ACC_RX=0
ACC_TX=0
PEAK_RX=0
PEAK_TX=0
OFFSET_SENT=0
PREV_CPU_ACTIVE=0
PREV_CPU_USED=0
PREV_CPU_TOTAL=0
if [ -f "$STATE_FILE" ]; then
  # shellcheck disable=SC1090
  . "$STATE_FILE" || true
fi
case "$PREV_TS" in ''|*[!0-9]*) PREV_TS=0 ;; esac
if [ "${PREV_CPU_ACTIVE:-0}" = "0" ] && [ "${PREV_CPU_USED:-0}" != "0" ]; then
  PREV_CPU_ACTIVE="$PREV_CPU_USED"
fi

RATE_BPS=0
if [ "$PREV_MONTH" != "$MONTH" ]; then
  ACC_RX=0
  ACC_TX=0
  PEAK_RX=0
  PEAK_TX=0
  PREV_RX="$CUR_RX"
  PREV_TX="$CUR_TX"
  PREV_TS="$NOW"
else
  DRX=$(awk -v c="$CUR_RX" -v p="$PREV_RX" 'BEGIN{printf "%.0f", (c>=p ? c-p : c)}')
  DTX=$(awk -v c="$CUR_TX" -v p="$PREV_TX" 'BEGIN{printf "%.0f", (c>=p ? c-p : c)}')
  ACC_RX=$(awk -v a="$ACC_RX" -v d="$DRX" 'BEGIN{printf "%.0f", a+d}')
  ACC_TX=$(awk -v a="$ACC_TX" -v d="$DTX" 'BEGIN{printf "%.0f", a+d}')
  DT=$(( NOW - PREV_TS ))
  if [ "$DT" -gt 0 ]; then
    RATE_BPS=$(awk -v d="$DTX" -v t="$DT" 'BEGIN{printf "%.0f", (d*8)/t}')
  fi
fi

TX_MONTHLY="$ACC_TX"
RX_MONTHLY="$ACC_RX"
SOURCE="procfs"

if command -v vnstat >/dev/null 2>&1; then
  ONELINE=$(LC_ALL=C TZ="$PROBE_TZ" vnstat --oneline b -i "$IFACE" 2>/dev/null || true)
  if [ -n "$ONELINE" ]; then
    VN_PAIR=$(printf '%s' "$ONELINE" | awk -F';' -v m="$MONTH" '
      NF >= 10 && index($8, m) == 1 && $9 ~ /^[0-9]+$/ && $10 ~ /^[0-9]+$/ { print $9, $10 }
    ')
    if [ -n "$VN_PAIR" ]; then
      V_RX=$(printf '%s' "$VN_PAIR" | awk '{print $1}')
      V_TX=$(printf '%s' "$VN_PAIR" | awk '{print $2}')
      if awk -v v="$V_TX" -v t="$TX_MONTHLY" 'BEGIN{exit !(v>t)}'; then TX_MONTHLY="$V_TX"; SOURCE="vnstat"; fi
      if awk -v v="$V_RX" -v r="$RX_MONTHLY" 'BEGIN{exit !(v>r)}'; then RX_MONTHLY="$V_RX"; SOURCE="vnstat"; fi
    fi
  fi
fi

if awk -v cur="$RX_MONTHLY" -v pk="$PEAK_RX" 'BEGIN{exit !(cur>pk)}'; then PEAK_RX="$RX_MONTHLY"; else RX_MONTHLY="$PEAK_RX"; fi
if awk -v cur="$TX_MONTHLY" -v pk="$PEAK_TX" 'BEGIN{exit !(cur>pk)}'; then PEAK_TX="$TX_MONTHLY"; else TX_MONTHLY="$PEAK_TX"; fi

OFFSET_FIELD=""
WILL_SEND_OFFSET=0
if [ "$OFFSET_SENT" -eq 0 ] && [ -n "${PROBE_INIT_OFFSET_GB:-}" ]; then
  CLEAN_OFF=$(printf '%s' "$PROBE_INIT_OFFSET_GB" | awk '/^[0-9]+(\.[0-9]+)?$/ {print $0}')
  if [ -n "$CLEAN_OFF" ]; then
    OFFSET_FIELD=",\"offset_gb\":${CLEAN_OFF}"
    WILL_SEND_OFFSET=1
  else
    OFFSET_SENT=1
  fi
fi

# Zero-sleep /proc/stat delta CPU calculation (awk-only to prevent mawk scientific notation & shell int overflow).
CPU_PCT=""
CUR_CPU_ACTIVE=0
CUR_CPU_TOTAL=0
CPU_LINE=$(awk 'NR==1{printf "%.0f %.0f\n", $2+$3+$4, $2+$3+$4+$5+$6+$7+$8}' /proc/stat 2>/dev/null || true)
if [ -n "$CPU_LINE" ]; then
  CUR_CPU_ACTIVE=$(printf '%s' "$CPU_LINE" | awk '{print $1}')
  CUR_CPU_TOTAL=$(printf '%s' "$CPU_LINE" | awk '{print $2}')
  CPU_PCT=$(awk -v a1="${PREV_CPU_ACTIVE:-0}" -v t1="${PREV_CPU_TOTAL:-0}" -v a2="$CUR_CPU_ACTIVE" -v t2="$CUR_CPU_TOTAL" 'BEGIN{if(t1+0>0 && t2+0>t1+0){p=(a2-a1)*100/(t2-t1); if(p<0)p=0; if(p>100)p=100; printf "%.1f", p} else print "0"}' 2>/dev/null || true)
fi

write_state() {
  if cat > "$STATE_FILE.tmp" <<EOF
PREV_MONTH="${MONTH}"
PREV_TS=${NOW}
PREV_RX=${CUR_RX}
PREV_TX=${CUR_TX}
ACC_RX=${ACC_RX}
ACC_TX=${ACC_TX}
PEAK_RX=${PEAK_RX}
PEAK_TX=${PEAK_TX}
OFFSET_SENT=${OFFSET_SENT}
PREV_CPU_ACTIVE=${CUR_CPU_ACTIVE}
PREV_CPU_TOTAL=${CUR_CPU_TOTAL}
EOF
  then
    mv -f "$STATE_FILE.tmp" "$STATE_FILE"
  else
    rm -f "$STATE_FILE.tmp" 2>/dev/null || true
  fi
}
write_state

HOST=$( (hostname 2>/dev/null || uname -n 2>/dev/null || echo unknown) | tr -dc 'A-Za-z0-9._-' )
[ -n "$HOST" ] || HOST="unknown"
SAFE_IFACE=$(printf '%s' "$IFACE" | tr -dc 'A-Za-z0-9._:-')

# Lightweight POSIX /proc telemetry piggyback (CPU, Mem, Root Disk, Load1, Uptime).
TELE_FIELDS=""
LOAD1=$(awk '{print $1}' /proc/loadavg 2>/dev/null | awk '/^[0-9]+(\.[0-9]+)?$/{print $0}' || true)
UP_SEC=$(awk '{printf "%.0f", $1}' /proc/uptime 2>/dev/null | awk '/^[0-9]+$/{print $0}' || true)
MEM_PCT=$(awk '/^MemTotal:/{t=$2} /^MemAvailable:/{a=$2} /^MemFree:/{f=$2} END{if(t>0){avail=(a>0?a:f); printf "%.1f", (t-avail)*100/t}}' /proc/meminfo 2>/dev/null || true)
DISK_PCT=$(LC_ALL=C df -Pk / 2>/dev/null | awk 'NR==2{gsub(/%/,"",$5); if($5 ~ /^[0-9]+$/) print $5}' || true)
if [ -n "$CPU_PCT" ]; then TELE_FIELDS="${TELE_FIELDS},\"cpu_pct\":${CPU_PCT}"; fi
if [ -n "$MEM_PCT" ]; then TELE_FIELDS="${TELE_FIELDS},\"mem_pct\":${MEM_PCT}"; fi
if [ -n "$DISK_PCT" ]; then TELE_FIELDS="${TELE_FIELDS},\"disk_pct\":${DISK_PCT}"; fi
if [ -n "$LOAD1" ]; then TELE_FIELDS="${TELE_FIELDS},\"load1\":${LOAD1}"; fi
if [ -n "$UP_SEC" ]; then TELE_FIELDS="${TELE_FIELDS},\"uptime_sec\":${UP_SEC}"; fi

PAYLOAD=$(printf '{"month":"%s","iface":"%s","hostname":"%s","source":"%s","tx_bytes":%s,"rx_bytes":%s,"rate_bps":%s%s%s}' \
  "$MONTH" "$SAFE_IFACE" "$HOST" "$SOURCE" "$TX_MONTHLY" "$RX_MONTHLY" "$RATE_BPS" "$OFFSET_FIELD" "$TELE_FIELDS")

RESP=$(http_post "$PROBE_ENDPOINT" "$PROBE_TOKEN" "$PAYLOAD" 2>/dev/null || true)

# Persist OFFSET_SENT=1 only after a 2xx report response confirming "ok":true.
if [ "$WILL_SEND_OFFSET" -eq 1 ] && printf '%s' "$RESP" | grep -Eq '"ok"[[:space:]]*:[[:space:]]*true'; then
  OFFSET_SENT=1
  write_state
fi

# If threshold was just crossed and server requests fast dual-evidence confirmation,
# immediately wait 6s and send one fresh confirmation sample instead of waiting for next tick.
if [ "$FAST_MODE" -eq 0 ] && printf '%s' "$RESP" | grep -q '"fast_confirm":true'; then
  release_lock
  trap - EXIT INT TERM
  sleep 6
  exec "$0" --fast
fi
AGENT
chmod 755 "$AGENT_BIN"

if command -v systemctl >/dev/null 2>&1 && [ -d /run/systemd/system ]; then
  cat > /etc/systemd/system/ecs-traffic-probe.service <<EOF
[Unit]
Description=ECS Controller Local Traffic Probe
After=network-online.target

[Service]
Type=oneshot
Environment="TZ=${PROBE_TZ}"
ExecStart=${AGENT_BIN}
EOF
  cat > /etc/systemd/system/ecs-traffic-probe.timer <<EOF
[Unit]
Description=Run ECS Traffic Probe every 15 seconds (fast-confirm on threshold)

[Timer]
OnBootSec=10s
OnUnitActiveSec=15s
AccuracySec=2s

[Install]
WantedBy=timers.target
EOF
  systemctl daemon-reload
  systemctl enable --now ecs-traffic-probe.timer
  "$AGENT_BIN" || true
  echo "ECS traffic probe installed and active via systemd timer (every 15s + 6s fast-confirm, POSIX + vnstat 1m)."
else
  if ! command -v crontab >/dev/null 2>&1; then
    echo "ERROR: Neither systemd nor crontab is available; please install cron/cronie and re-run." >&2
    exit 1
  fi
  cat > "$TICK_BIN" <<EOF
#!/bin/sh
PATH="/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin"
export PATH
for _t in 1 2 3 4; do
  ${AGENT_BIN} >/dev/null 2>&1 &
  [ "\$_t" -lt 4 ] && sleep 15
done
wait
EOF
  chmod 755 "$TICK_BIN"
  CRON_STARTED=0
  if command -v rc-update >/dev/null 2>&1; then
    rc-update add crond default >/dev/null 2>&1 || rc-update add cron default >/dev/null 2>&1 || true
  fi
  if command -v rc-service >/dev/null 2>&1; then
    if rc-service crond start >/dev/null 2>&1 || rc-service cron start >/dev/null 2>&1; then
      CRON_STARTED=1
    fi
  fi
  if [ "$CRON_STARTED" -eq 0 ]; then
    if (command -v pgrep >/dev/null 2>&1 && (pgrep -x crond >/dev/null 2>&1 || pgrep -x cron >/dev/null 2>&1)) || \
       (ps -ef 2>/dev/null || ps 2>/dev/null) | grep -E '(^|[[:space:]/])[c]rond?([[:space:]]|$)' >/dev/null 2>&1; then
      CRON_STARTED=1
    elif command -v crond >/dev/null 2>&1; then
      if crond -b >/dev/null 2>&1 || crond >/dev/null 2>&1; then
        CRON_STARTED=1
      fi
    elif command -v cron >/dev/null 2>&1; then
      if cron >/dev/null 2>&1; then
        CRON_STARTED=1
      fi
    fi
  fi
  if [ "$CRON_STARTED" -eq 0 ]; then
    echo "WARNING: crontab installed, but no cron daemon (crond/cron) could be started automatically; please start crond/cron manually." >&2
  fi
  (crontab -l 2>/dev/null | grep -v "ecs-traffic-probe" || true; echo "* * * * * ${TICK_BIN} >/dev/null 2>&1") | crontab -
  "$AGENT_BIN" || true
  echo "ECS traffic probe installed and active via crontab (every 15s + 6s fast-confirm, POSIX + vnstat 1m)."
fi
`

func (s *Server) verifyProbeRequestToken(w http.ResponseWriter, r *http.Request) (*app.TrafficProbe, bool) {
	ip := s.remoteIP(r)
	if s.countRate("token_fail:"+ip, time.Minute) >= 20 {
		s.error(w, http.StatusTooManyRequests, "认证失败次数过多，请稍后再试")
		return nil, false
	}
	token := bearerOrHeaderToken(r)
	probe, err := s.Store.GetProbeByToken(token)
	if err != nil || probe == nil {
		if s.recordRate("token_fail:"+ip, time.Minute) > 20 {
			s.error(w, http.StatusTooManyRequests, "认证失败次数过多，请稍后再试")
			return nil, false
		}
		s.error(w, http.StatusUnauthorized, "探针 Token 无效")
		return nil, false
	}
	return probe, true
}

func (s *Server) handleProbeConfig(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		s.error(w, http.StatusMethodNotAllowed, "仅支持 GET 请求")
		return
	}
	probe, ok := s.verifyProbeRequestToken(w, r)
	if !ok {
		return
	}
	acc, err := s.Store.Account(probe.AccountID, false)
	if err != nil || acc == nil {
		s.error(w, http.StatusNotFound, "实例不存在")
		return
	}
	quota := s.Store.PoolLimit(*acc)
	s.json(w, http.StatusOK, map[string]any{
		"ok":          true,
		"account_id":  acc.ID,
		"instance_id": acc.InstanceID,
		"region_id":   acc.RegionID,
		"net_mode":    probe.NetMode,
		"quota_gb":    quota,
		"api_gb":      math.Round(acc.TrafficUsed*10000) / 10000,
		"month":       app.BillingCycleKey(time.Now(), acc.TrafficResetDay),
	})
}

func (s *Server) handleProbeUninstall(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		s.error(w, http.StatusMethodNotAllowed, "仅支持 POST 请求")
		return
	}
	probe, ok := s.verifyProbeRequestToken(w, r)
	if !ok {
		return
	}
	_ = s.Store.DeleteProbe(probe.AccountID)
	s.Store.AddLog("info", fmt.Sprintf("探针已从实例 %s 卸载并自动注销", probe.InstanceID))
	s.json(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleProbeReport(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		s.error(w, http.StatusMethodNotAllowed, "仅支持 POST 请求")
		return
	}
	probe, ok := s.verifyProbeRequestToken(w, r)
	if !ok {
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 16<<10)
	data, err := readJSON(r)
	if err != nil {
		s.error(w, http.StatusBadRequest, err.Error())
		return
	}
	now := time.Now()
	calMonth := app.BillingNow(now).Format("2006-01")
	account, accErr := s.Store.Account(probe.AccountID, false)
	acctCycle := calMonth
	if accErr == nil && account != nil {
		acctCycle = app.BillingCycleKey(now, account.TrafficResetDay)
	}
	reqMonth := strings.TrimSpace(stringValue(data["month"]))
	if (reqMonth != "" && reqMonth != calMonth && reqMonth != acctCycle) || data["tx_bytes"] == nil {
		s.error(w, 400, "需要本月的出站字节数")
		return
	}
	month := acctCycle
	tx, validTx := parseStrictNonNegFloat(data["tx_bytes"], float64(int64(1)<<51))
	if !validTx {
		s.error(w, 400, "出站计数异常")
		return
	}
	rx := 0.0
	if rawRx, hasRx := data["rx_bytes"]; hasRx && rawRx != nil {
		var validRx bool
		rx, validRx = parseStrictNonNegFloat(rawRx, float64(int64(1)<<51))
		if !validRx {
			s.error(w, 400, "入站计数异常")
			return
		}
	}
	rateBps := 0.0
	if rawRate, hasRate := data["rate_bps"]; hasRate && rawRate != nil {
		var validRate bool
		rateBps, validRate = parseStrictNonNegFloat(rawRate, 1e13)
		if !validRate {
			s.error(w, 400, "速率计数异常")
			return
		}
	}
	iface := strings.TrimSpace(stringValue(data["iface"]))
	if len(iface) > 32 || !probeIfaceRe.MatchString(iface) {
		s.error(w, 400, "网卡名称格式无效")
		return
	}
	hostname := sanitizeProbeHostname(stringValue(data["hostname"]))
	source := fallback(strings.TrimSpace(stringValue(data["source"])), "procfs")
	if source != "vnstat" && source != "procfs" {
		s.error(w, 400, "探针数据源无效")
		return
	}
	if probe.LastReportAt > 0 && probe.BillingMonth == month && accErr == nil && account != nil && account.InternetBandwidth > 0 {
		seconds := max(now.Unix()-probe.LastReportAt, 1)
		maxDelta := float64(seconds+10)*float64(account.InternetBandwidth)*1e6/8*2 + (1 << 30)
		if tx > probe.TxBytes && tx-probe.TxBytes > maxDelta {
			s.error(w, 422, "出站增量异常，等待复核")
			return
		}
		if probe.NetMode == "shared_bw" && rx > probe.RxBytes && rx-probe.RxBytes > maxDelta {
			s.error(w, 422, "入站增量异常，等待复核")
			return
		}
	}

	quotaLimit := 0.0
	if accErr == nil && account != nil {
		quotaLimit = s.Store.PoolLimit(*account)
	}

	candidateBytes := tx
	if probe.NetMode == "shared_bw" && rx > candidateBytes {
		candidateBytes = rx
	}
	candidateOffsetBytes := probe.CalibrationOffsetBytes
	if probe.BillingMonth != month {
		candidateOffsetBytes = 0
	}
	hasValidOffset := false
	var requestedOffsetBytes float64
	if rawOff, hasOff := data["offset_gb"]; hasOff && rawOff != nil {
		offGB, validOff := parseStrictNonNegFloat(rawOff, 1e9)
		if !validOff {
			s.error(w, 400, "校准偏移参数异常")
			return
		}
		if probe.LastReportAt == 0 && probe.CalibrationOffsetBytes == 0 && (quotaLimit <= 0 || offGB <= quotaLimit) {
			hasValidOffset = true
			requestedOffsetBytes = offGB * (1 << 30)
			candidateOffsetBytes = requestedOffsetBytes
		}
	}

	if accErr == nil && account != nil {
		candidateGB := (candidateBytes + candidateOffsetBytes) / (1 << 30)
		apiAvail := account.TrafficAPIStatus == "ok" && account.TrafficBillingMonth == month
		if !worker.ProbeGuardValid(candidateGB, account.TrafficUsed, quotaLimit, apiAvail) {
			s.json(w, http.StatusOK, map[string]any{
				"ok":              false,
				"effective_gb":    probe.EffectiveGB,
				"net_mode":        probe.NetMode,
				"max_traffic":     quotaLimit,
				"over_threshold":  false,
				"outlier_ignored": true,
				"reason":          "探针读数超出合理范围，已忽略",
			})
			return
		}
	}

	if hasValidOffset {
		_, _ = s.Store.SetProbeCalibrationOffset(probe.AccountID, requestedOffsetBytes)
	}

	updated, err := s.Store.RecordProbeReport(
		probe.AccountID,
		month,
		iface,
		hostname,
		source,
		tx,
		rx,
		rateBps,
		now,
	)
	if err != nil {
		s.error(w, http.StatusInternalServerError, "探针上报保存失败: "+err.Error())
		return
	}
	// Record optional piggybacked /proc host telemetry (preserving previous CPU on 1st delta tick).
	cpuPct, memPct, diskPct, load1 := probe.CPUPct, probe.MemPct, probe.DiskPct, probe.Load1
	uptimeSec := probe.UptimeSec
	hasTele := false
	if v, ok := parseStrictNonNegFloat(data["cpu_pct"], 100); ok {
		cpuPct, hasTele = v, true
	}
	if v, ok := parseStrictNonNegFloat(data["mem_pct"], 100); ok {
		memPct, hasTele = v, true
	}
	if v, ok := parseStrictNonNegFloat(data["disk_pct"], 100); ok {
		diskPct, hasTele = v, true
	}
	if v, ok := parseStrictNonNegFloat(data["load1"], 10000); ok {
		load1, hasTele = v, true
	}
	if v, ok := parseStrictNonNegFloat(data["uptime_sec"], 1e10); ok {
		uptimeSec, hasTele = int64(v), true
	}
	if hasTele {
		_ = s.Store.RecordProbeTelemetry(probe.AccountID, cpuPct, memPct, diskPct, load1, uptimeSec)
	}
	if probe.OfflineAlertedAt > 0 {
		_ = s.Store.SetProbeOfflineAlerted(probe.AccountID, 0)
		label := probe.InstanceID
		if account != nil {
			label = accountDisplay(*account)
		}
		s.Store.AddLog("info", fmt.Sprintf("本地流量探针已恢复在线：%s", label))
	}

	overThreshold := false
	nearThreshold := false
	fastConfirm := false
	poolUsedGB := updated.EffectiveGB
	headroomGB := 0.0
	threshold := numberFloat(s.Store.GetSetting("traffic_threshold", "95"))
	if threshold <= 0 || threshold > 100 {
		threshold = 95
	}
	if accErr == nil && account != nil {
		used, peers, poolErr := s.Store.ProbePool(*account)
		if poolErr != nil {
			s.error(w, 500, "流量池读取失败")
			return
		}
		poolUsedGB = used
		poolCMS := 0.0
		poolCDT := 0.0
		poolAPIAvail := false
		seenInst := map[string]bool{}
		for _, member := range peers {
			instKey := member.RegionID + "|" + member.InstanceID
			if seenInst[instKey] {
				continue
			}
			seenInst[instKey] = true
			memberCycle := app.BillingCycleKey(now, member.TrafficResetDay)
			if member.TrafficBillingMonth == memberCycle || member.TrafficBillingMonth == "" {
				if member.TrafficAPIStatus == "fallback_cdt" {
					if member.TrafficUsed > poolCDT {
						poolCDT = member.TrafficUsed
					}
					poolAPIAvail = true
				} else if member.TrafficAPIStatus == "ok" || (member.TrafficAPIStatus == "" && member.TrafficUsed > 0) {
					poolCMS += member.TrafficUsed
					poolAPIAvail = true
				}
			}
		}
		poolScope := s.Store.PoolKeyForAccount(*account)
		cdtTTL := max(5*time.Minute, min(30*time.Minute, time.Duration(s.Store.Interval()+60)*time.Second))
		if poolScope != "" {
			if cached, ok := s.Store.GetSharedBillingCache(poolScope, "cdt_traffic", calMonth, cdtTTL); ok {
				if cdtVal := numberFloat(cached["traffic"]); cdtVal > poolCDT {
					poolCDT = cdtVal
				}
				poolAPIAvail = true
			}
		}
		poolBaseline := max(poolCMS, poolCDT)
		poolGuardOK := worker.ProbeGuardValid(used, poolBaseline, quotaLimit, poolAPIAvail)
		dedupPoolKey := poolScope
		if dedupPoolKey == "" {
			dedupPoolKey = fmt.Sprintf("acc:%d", account.ID)
		}

		thresholdLine := quotaLimit * threshold / 100
		if quotaLimit > 0 {
			headroomGB = max(0, thresholdLine-used)
			nearPct := max(threshold-8, 50)
			nearThreshold = poolGuardOK && used >= quotaLimit*nearPct/100
		}
		if poolGuardOK && quotaLimit > 0 && used >= thresholdLine {
			overThreshold = true
			action := s.Store.GetSetting("threshold_action", "stop_and_notify")
			if action != "notify_only" && s.Store.GetSetting("dry_run", "0") != "1" {
				for _, member := range peers {
					if member.InstanceStatus == "Running" && !s.Store.Fixed(member.ID) {
						fastConfirm = true
						break
					}
				}
			}
			inFlightKey := "protect:" + dedupPoolKey
			if _, loaded := s.probeEnforceInFlight.LoadOrStore(inFlightKey, struct{}{}); !loaded {
				peersCopy := append([]app.Account(nil), peers...)
				go func(key string, list []app.Account, u float64) {
					defer s.probeEnforceInFlight.Delete(key)
					for _, member := range list {
						if member.InstanceStatus == "Running" {
							s.enforceProbeProtection(member.ID, u)
						}
					}
				}(inFlightKey, peersCopy, used)
			}
		} else if poolGuardOK && quotaLimit > 0 && s.Store.GetSetting("auto_throttle_enabled", "0") == "1" {
			pct := used / quotaLimit * 100
			trigPct := numberFloat(s.Store.GetSetting("auto_throttle_percent", "85"))
			if trigPct > 0 && trigPct < threshold && pct >= trigPct {
				inFlightKey := "throttle:" + dedupPoolKey
				if _, loaded := s.probeEnforceInFlight.LoadOrStore(inFlightKey, struct{}{}); !loaded {
					peersCopy := append([]app.Account(nil), peers...)
					go func(key string, list []app.Account, p, th float64) {
						defer s.probeEnforceInFlight.Delete(key)
						for _, member := range list {
							if member.InstanceStatus == "Running" {
								s.enforceProbeAutoThrottle(member.ID, p, th)
							}
						}
					}(inFlightKey, peersCopy, pct, threshold)
				}
			}
		}
	}

	recInterval := 15
	if nearThreshold || rateBps >= 80e6 {
		recInterval = 10
	}
	s.json(w, http.StatusOK, map[string]any{
		"ok":                       true,
		"effective_gb":             updated.EffectiveGB,
		"pool_used_gb":             poolUsedGB,
		"headroom_gb":              headroomGB,
		"threshold_pct":            threshold,
		"net_mode":                 updated.NetMode,
		"max_traffic":              quotaLimit,
		"over_threshold":           overThreshold,
		"near_threshold":           nearThreshold,
		"fast_confirm":             fastConfirm,
		"recommended_interval_sec": recInterval,
		"outlier_ignored":          false,
	})
}

func (s *Server) enforceProbeAutoThrottle(accountID int64, usagePct, threshold float64) {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	account, err := s.Store.Account(accountID, false)
	if err != nil || account == nil || account.InstanceStatus != "Running" || account.CloudPresence == "missing" {
		return
	}
	client := s.clientForAccount(*account)
	if client == nil {
		return
	}
	w := s.helperWorker()
	_, _ = w.ApplyAutoThrottle(ctx, client, account, time.Now(), usagePct, threshold, "探针")
}

func (s *Server) enforceProbeProtection(accountID int64, probeGB float64) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	account, err := s.Store.Account(accountID, false)
	if err != nil || account == nil || account.InstanceStatus != "Running" || account.CloudPresence == "missing" {
		return
	}
	w := s.helperWorker()
	threshold, _ := strconv.ParseFloat(s.Store.GetSetting("traffic_threshold", "95"), 64)
	if threshold <= 0 || threshold > 100 {
		threshold = 95
	}
	thresholdAction := s.Store.GetSetting("threshold_action", "stop_and_notify")
	shutdownMode := s.Store.GetSetting("shutdown_mode", "KeepCharging")
	client := s.clientForAccount(*account)
	if client == nil {
		return
	}
	_ = w.ApplyImmediateProtection(ctx, client, account, probeGB, threshold, thresholdAction, shutdownMode)
}

func probeCommands(baseURL, token string) (installCmd, headerInstallCmd, uninstallCmd string) {
	baseURL = strings.TrimRight(safeShellString(baseURL), "/")
	token = safeShellString(token)
	if baseURL == "" {
		return "", "", ""
	}
	uninstallCmd = fmt.Sprintf("curl -fsSL '%s/probe/install.sh' | sh -s -- --uninstall", baseURL)
	if token != "" {
		installCmd = fmt.Sprintf("curl -fsSL '%s/probe/install.sh' | sh -s -- --endpoint '%s/api/probe/report' --token '%s'", baseURL, baseURL, token)
		headerInstallCmd = fmt.Sprintf("curl -fsSL -H 'Authorization: Bearer %s' '%s/probe/install.sh' | sh", token, baseURL)
	}
	return
}

func (s *Server) getProbeAction(w http.ResponseWriter, r *http.Request, data map[string]any) {
	id := int64(number(data["accountId"], number(r.URL.Query().Get("accountId"), 0)))
	if id <= 0 {
		probes, err := s.Store.ListProbes()
		if err != nil {
			s.error(w, http.StatusInternalServerError, "读取探针列表失败")
			return
		}
		s.json(w, http.StatusOK, map[string]any{"success": true, "data": probes})
		return
	}
	acc, err := s.Store.Account(id, false)
	if err != nil {
		s.error(w, http.StatusNotFound, "实例不存在")
		return
	}
	probe, err := s.Store.GetProbeByAccount(id)
	if err != nil {
		s.error(w, http.StatusInternalServerError, "读取探针失败")
		return
	}
	baseURL := s.publicBaseURL(r)
	tok := ""
	if probe != nil {
		tok = probe.Token
	}
	installCmd, headerCmd, uninstallCmd := probeCommands(baseURL, tok)
	s.json(w, http.StatusOK, map[string]any{
		"success":          true,
		"data":             probe,
		"instanceId":       acc.InstanceID,
		"apiGb":            acc.TrafficUsed,
		"quotaGb":          s.Store.PoolLimit(*acc),
		"installCmd":       installCmd,
		"headerInstallCmd": headerCmd,
		"uninstallCmd":     uninstallCmd,
	})
}

func (s *Server) createProbeTokenAction(w http.ResponseWriter, r *http.Request, data map[string]any) {
	id := int64(number(data["accountId"], 0))
	acc, err := s.Store.Account(id, false)
	if err != nil {
		s.error(w, http.StatusNotFound, "实例不存在")
		return
	}
	probe, err := s.Store.EnsureProbeWithMode(id, acc.InstanceID, truthy(data["rotate"]), stringValue(data["netMode"]))
	if err != nil {
		s.error(w, http.StatusInternalServerError, "生成探针密钥失败: "+err.Error())
		return
	}
	baseURL := s.publicBaseURL(r)
	installCmd, headerCmd, uninstallCmd := probeCommands(baseURL, probe.Token)
	s.json(w, http.StatusOK, map[string]any{
		"success":          true,
		"data":             probe,
		"installCmd":       installCmd,
		"headerInstallCmd": headerCmd,
		"uninstallCmd":     uninstallCmd,
	})
}

func (s *Server) setProbeModeAction(w http.ResponseWriter, data map[string]any) {
	id := int64(number(data["accountId"], 0))
	if id <= 0 {
		s.error(w, http.StatusBadRequest, "实例 ID 无效")
		return
	}
	acc, err := s.Store.Account(id, false)
	if err != nil || acc == nil {
		s.error(w, http.StatusNotFound, "实例不存在")
		return
	}
	var updated *app.TrafficProbe
	if mode := stringValue(data["netMode"]); mode != "" {
		if existing, _ := s.Store.GetProbeByAccount(id); existing == nil {
			updated, err = s.Store.EnsureProbeWithMode(id, acc.InstanceID, false, mode)
		} else {
			updated, err = s.Store.SetProbeNetMode(id, mode)
		}
		if err != nil {
			s.error(w, http.StatusBadRequest, err.Error())
			return
		}
	}
	if rawOff, hasOff := data["calibrationOffsetGb"]; hasOff {
		offGB, validOff := parseStrictNonNegFloat(rawOff, 1e9)
		limit := s.Store.PoolLimit(*acc)
		if !validOff || offGB < 0 || (limit > 0 && offGB > limit*1.5) {
			s.error(w, http.StatusBadRequest, "校准偏移值超出流量池合理范围")
			return
		}
		updated, err = s.Store.SetProbeCalibrationOffset(id, offGB*(1<<30))
		if err != nil {
			s.error(w, http.StatusBadRequest, err.Error())
			return
		}
	}
	if updated == nil {
		updated, _ = s.Store.GetProbeByAccount(id)
	}
	s.json(w, http.StatusOK, map[string]any{"success": true, "data": updated})
}

func (s *Server) deleteProbeAction(w http.ResponseWriter, data map[string]any) {
	id := int64(number(data["accountId"], 0))
	if err := s.Store.DeleteProbe(id); err != nil {
		s.error(w, http.StatusInternalServerError, "删除探针失败")
		return
	}
	s.json(w, http.StatusOK, map[string]any{"success": true})
}

func (s *Server) calibrateProbeAction(w http.ResponseWriter, r *http.Request, data map[string]any) {
	id := int64(number(data["accountId"], 0))
	if id <= 0 {
		s.error(w, http.StatusBadRequest, "实例 ID 无效")
		return
	}
	acc, err := s.Store.Account(id, false)
	if err != nil || acc == nil {
		s.error(w, http.StatusNotFound, "实例不存在")
		return
	}
	month := app.BillingCycleKey(time.Now(), acc.TrafficResetDay)
	targetGB := acc.TrafficUsed
	explicitTarget := false
	if rawTarget, has := data["targetGb"]; has && rawTarget != nil {
		v, ok := parseStrictNonNegFloat(rawTarget, 1e9)
		if !ok {
			s.error(w, http.StatusBadRequest, "校准目标流量 (targetGb) 格式无效")
			return
		}
		targetGB = v
		explicitTarget = true
	} else if s.isSoleCDTPoolMember(*acc) {
		if cli := s.clientForAccount(*acc); cli != nil {
			tCtx, cancel := context.WithTimeout(r.Context(), 8*time.Second)
			if cdtGB, cErr := cli.GetTraffic(tCtx, acc.RegionID); cErr == nil && cdtGB > targetGB {
				targetGB = cdtGB
			}
			cancel()
		}
	}
	applied, effectiveGB, err := s.Store.ManualCalibrateProbe(acc.ID, month, targetGB*(1<<30), explicitTarget)
	if err != nil {
		s.error(w, http.StatusBadRequest, "探针校准失败: "+err.Error())
		return
	}
	updated, _ := s.Store.GetProbeByAccount(acc.ID)
	if !applied {
		s.json(w, http.StatusOK, map[string]any{
			"success":  true,
			"applied":  false,
			"data":     updated,
			"targetGb": effectiveGB,
			"message":  fmt.Sprintf("探针当前读数 (%.2f GB) 已不低于云端基准 (%.2f GB)，无需上调", effectiveGB, targetGB),
		})
		return
	}
	s.Store.AddLog("info", fmt.Sprintf("手动一键校准本地探针：%s 对齐至 %.2f GB", accountDisplay(*acc), targetGB))
	s.json(w, http.StatusOK, map[string]any{"success": true, "applied": true, "data": updated, "targetGb": targetGB, "message": fmt.Sprintf("探针已对齐至 %.2f GB", targetGB)})
}

// isSoleCDTPoolMember reports whether acc is the only live instance sharing its
// Alibaba Cloud CDT pool. Only then is account-wide GetTraffic safe to apply as
// an individual instance probe calibration baseline.
func (s *Server) isSoleCDTPoolMember(acc app.Account) bool {
	groups, err := s.Store.LoadGroups()
	if err != nil {
		return false
	}
	poolByGroup := make(map[string]string, len(groups))
	for _, g := range groups {
		poolByGroup[g.GroupKey] = g.PoolID()
	}
	targetPool := poolByGroup[acc.GroupKey]
	if targetPool == "" {
		return false
	}
	accounts, err := s.Store.LoadAccounts(false)
	if err != nil {
		return false
	}
	count := 0
	for _, a := range accounts {
		if a.InstanceID == "" || a.CloudPresence == "missing" {
			continue
		}
		if poolByGroup[a.GroupKey] == targetPool {
			count++
			if count > 1 {
				return false
			}
		}
	}
	return count == 1
}

func (s *Server) helperWorker() *worker.Worker {
	return &worker.Worker{
		AsyncNotifications: true, Store: s.Store,
		Cloud: s.Cloud,
		CloudFactory: func(group app.AccountGroup) cloud.Client {
			if s.CloudFactory != nil {
				return s.CloudFactory(app.Account{AccessKeyID: group.AccessKeyID, AccessKeySecret: group.AccessKeySecret, RegionID: group.RegionID, SiteType: group.SiteType})
			}
			return s.Cloud
		},
		Log: s.Log,
	}
}

func (s *Server) publicBaseURL(r *http.Request) string {
	if configured := strings.TrimSpace(s.Store.GetSetting("public_url", "")); configured != "" {
		if cleanPub, err := validatePublicURL(configured); err == nil && cleanPub != "" {
			return cleanPub
		}
	}
	host := s.forwardedHost(r)
	if !app.ValidHostHeader(host) {
		return ""
	}
	return s.requestOrigin(r, host)
}

func bearerOrHeaderToken(r *http.Request) string {
	if r == nil {
		return ""
	}
	if auth := strings.TrimSpace(r.Header.Get("Authorization")); auth != "" {
		if len(auth) > 7 && strings.EqualFold(auth[:7], "bearer ") {
			return strings.TrimSpace(auth[7:])
		}
	}
	if key := strings.TrimSpace(r.Header.Get("X-API-Key")); key != "" {
		return key
	}
	return ""
}
