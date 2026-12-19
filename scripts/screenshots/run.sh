#!/usr/bin/env bash
# Takes the screenshots of the README and the website (docs/screenshots) in a
# throwaway profile with invented data, then redraws the pictures built from
# them (docs/brand/compose.py). Nothing touches your own database, app,
# keyring or D-Bus session: everything runs under $WORK, on a virtual screen,
# in a private D-Bus session with its own unlocked keyring.
#
#   scripts/screenshots/run.sh            # everything: build, seed, capture, compose, stop
#   scripts/screenshots/run.sh build|seed|desktop <light|dark>|phone <light|dark>|process|stop
#
# Needs Go, Node (the frontend's node_modules installed), Xvfb, xdotool, maim,
# ImageMagick 7, Inkscape 1.x, openssl, gnome-keyring, dbus-run-session, the
# Liberation and Nimbus Sans fonts, and network access for the feeds.
set -euo pipefail

REPO=$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)
HERE=$REPO/scripts/screenshots
WORK=${WORK:-${TMPDIR:-/tmp}/life-screenshots}
BIN=$WORK/bin
DPY=${SCREENSHOT_DISPLAY:-:97}
OUT=$REPO/docs/screenshots
case $WORK in
  /|"$HOME"|"$HOME"/|"$REPO"|"$REPO"/*|"") echo "WORK=$WORK: choose a folder of its own" >&2; exit 2 ;;
esac
mkdir -p "$WORK" "$BIN" "$WORK/raw"

# The profile: every path under $WORK, the CLI without D-Bus.
profile() {
  export HOME=$WORK/home XDG_CONFIG_HOME=$WORK/home/.config XDG_DATA_HOME=$WORK/home/.local/share
  export XDG_STATE_HOME=$WORK/home/.local/state XDG_CACHE_HOME=$WORK/home/.cache XDG_RUNTIME_DIR=$WORK/run
  export TZ=${TZ:-Europe/Brussels} LANG=en_US.UTF-8 EDITOR=true VISUAL=true
  export SSL_CERT_FILE=$WORK/srv/lifed.crt
}

# build: life, lifed, and the app twice from a copy of the checkout: as it is,
# and with the phone layout forced on (the same frontend Android shows).
build() {
  local src=$WORK/src
  rsync -a --delete --exclude .git --exclude 'app/wails/frontend/node_modules' --exclude 'app/wails/frontend/dist' \
    --exclude 'app/wails/bin' --exclude docs/mockups "$REPO/" "$src/"
  ln -sfn "$REPO/app/wails/frontend/node_modules" "$src/app/wails/frontend/node_modules"
  (cd "$src" && go build -o "$BIN/life" ./cmd/life && go build -o "$BIN/lifed" ./cmd/lifed)
  local flags=(-tags production -trimpath -buildvcs=false -ldflags=-w\ -s)
  (cd "$src/app/wails/frontend" && npm run build >/dev/null)
  (cd "$src/app/wails" && go build "${flags[@]}" -o "$BIN/life-desktop" .)
  local p=$src/app/wails/frontend/src/lib/platform.ts
  sed -i 's|  return p ? p.mobile : guessMobile(userAgent)|  return true // screenshots: the phone layout|' "$p"
  grep -q 'screenshots: the phone layout' "$p" || { echo "platform.ts changed: update the phone patch in run.sh" >&2; exit 1; }
  (cd "$src/app/wails/frontend" && npm run build >/dev/null)
  (cd "$src/app/wails" && go build "${flags[@]}" -o "$BIN/life-phone" .)
  git -C "$REPO" show HEAD:app/wails/frontend/src/lib/platform.ts >"$p"
  echo "built from $(git -C "$REPO" rev-parse --short HEAD)"
}

server_up() {
  pgrep -f "^$BIN/lifed --config" >/dev/null && return
  if curl -s -k -o /dev/null https://127.0.0.1:18443/; then
    echo "port 18443 is taken by another server: stop it first" >&2; exit 1
  fi
  setsid nohup "$BIN/lifed" --config "$WORK/srv/lifed.toml" serve >>"$WORK/lifed.log" 2>&1 &
  for _ in $(seq 50); do curl -s --cacert "$WORK/srv/lifed.crt" -o /dev/null https://127.0.0.1:18443/ && return; sleep 0.1; done
  echo "lifed did not start: see $WORK/lifed.log" >&2; exit 1
}

pair_code() { "$BIN/lifed" --config "$WORK/srv/lifed.toml" pair | grep -oE '[A-Z0-9]{4,}(-[A-Z0-9]{4,})+' | head -1; }

# seed: a new profile and server, paired, with the invented data.
seed() {
  stop
  command rm -rf "$WORK/home" "$WORK/run" "$WORK/srv"
  mkdir -p "$WORK/home/.config/life" "$WORK/home/.config/fontconfig" "$WORK/home/.local/state/life" "$WORK/run" "$WORK/srv/data"
  chmod 700 "$WORK/run"
  cp "$HERE/fonts.conf" "$WORK/home/.config/fontconfig/fonts.conf"
  printf 'timezone = "%s"\nweek_start = "monday"\n' "${TZ:-Europe/Brussels}" >"$WORK/home/.config/life/config.toml"
  openssl req -x509 -newkey ec -pkeyopt ec_paramgen_curve:P-256 -nodes -days 30 -subj /CN=localhost \
    -addext subjectAltName=DNS:localhost,IP:127.0.0.1 -keyout "$WORK/srv/lifed.key" -out "$WORK/srv/lifed.crt" 2>/dev/null
  cat >"$WORK/srv/lifed.toml" <<EOF
listen   = "127.0.0.1:18443"
data_dir = "$WORK/srv/data"

[tls]
mode      = "files"
cert_file = "$WORK/srv/lifed.crt"
key_file  = "$WORK/srv/lifed.key"
EOF
  "$BIN/lifed" --config "$WORK/srv/lifed.toml" migrate >/dev/null
  profile
  server_up
  export DBUS_SESSION_BUS_ADDRESS=disabled:
  LIFE_TOKEN=$("$BIN/life" login --print-token --code "$(pair_code)" https://127.0.0.1:18443)
  export LIFE_TOKEN
  . "$HERE/seed.sh"
}

# start <light|dark> <desktop|phone>: the app on the virtual screen, its window placed and sized.
start() {
  local theme=$1 mode=$2 app=life-desktop scale=2 size="3200 2000"
  [ "$mode" = phone ] && app=life-phone scale=3 size="1236 2745"
  if [ ! -e "/tmp/.X11-unix/X${DPY#:}" ]; then
    setsid nohup Xvfb "$DPY" -screen 0 3200x2800x24 -nolisten tcp >"$WORK/xvfb.log" 2>&1 &
    for _ in $(seq 50); do [ -e "/tmp/.X11-unix/X${DPY#:}" ] && break; sleep 0.1; done
  fi
  profile
  server_up
  printf '{"theme":"%s","language":"en"}\n' "$theme" >"$XDG_STATE_HOME/life/desktop.json"
  local code; code=$(pair_code)
  # A private D-Bus session with its own keyring under $WORK/run, where
  # `life login` stores the token the app reads.
  DISPLAY=$DPY GDK_BACKEND=x11 GDK_SCALE=$scale LIBGL_ALWAYS_SOFTWARE=1 \
    setsid nohup dbus-run-session -- bash -c '
      eval "$(printf screenshots | gnome-keyring-daemon --unlock --components=secrets --daemonize)"
      export GNOME_KEYRING_CONTROL
      "$0/life" login --code "$1" https://127.0.0.1:18443 >/dev/null
      exec "$0/$2"' "$BIN" "$code" "$app" >"$WORK/app.log" 2>&1 &
  sleep 8
  local w; w=$(DISPLAY=$DPY xdotool search --name '^Life$' | tail -1)
  DISPLAY=$DPY xdotool windowsize "$w" $size windowmove "$w" 0 0
  sleep 2
}

# stop: the app's session and keyring; with "all", also lifed and Xvfb.
stop() {
  for p in $(pgrep -f "$BIN/life-(desktop|phone)" || true); do
    local sid; sid=$(ps -o sid= -p "$p" | tr -d ' ')
    [ -n "$sid" ] && ps -eo pid=,sid= | awk -v s="$sid" '$2==s{print $1}' | xargs -r kill 2>/dev/null || true
  done
  for p in $(pgrep -f 'gnome-keyring-daemon --unlock --components=secrets --daemonize' || true); do
    tr '\0' '\n' <"/proc/$p/environ" 2>/dev/null | grep -qx "XDG_RUNTIME_DIR=$WORK/run" && kill "$p" || true
  done
  if [ "${1:-}" = all ]; then
    for p in $(pgrep -f "^$BIN/lifed --config" || true) $(pgrep -f "^Xvfb $DPY " || true); do kill "$p"; done
  fi
  sleep 1
}

S=2; G=3200x2000+0+0
click() { DISPLAY=$DPY xdotool mousemove $(( $1 * S )) $(( $2 * S )) click 1; sleep "${3:-1.2}"; }
shot() { DISPLAY=$DPY xdotool mousemove 3199 2799; sleep 0.4; DISPLAY=$DPY maim -u -g "$G" "$WORK/raw/$1.png"; }

# desktop <theme>: the screens of the README's gallery, 1600×1000 at 2×.
# The clicks follow the menu and the screens' layout: update them when those move.
desktop() {
  local t=$1; stop; start "$t" desktop; S=2; G=3200x2000+0+0
  click 70 115; shot "today-$t"
  click 70 149; shot "tasks-$t"
  click 70 183; shot "calendar-$t"
  click 70 474; click 300 824 1.5; shot "notes-$t"            # Notes → Go concurrency patterns
  click 70 217; click 260 502 1.5; shot "journal-$t"          # Journal → three days ago
  click 70 285 2; shot "bookmarks-$t"
  click 70 319 2; click 632 72 1.5; click 700 180 2; shot "feeds-$t"   # Feeds → All → the newest entry
  stop
}

# phone <theme>: the phone layout, 412×915 at 3×, by its tab bar.
phone() {
  local t=$1; stop; start "$t" phone; S=3; G=1236x2745+0+0
  click 34 885; shot "phone-today-$t"
  click 170 885; shot "phone-calendar-$t"
  click 101 885; shot "phone-items-$t"
  stop
}

# process: rounded, bordered, 256-colour PNGs into docs/screenshots, then the composites.
process() {
  mkdir -p "$OUT"
  for f in "$WORK"/raw/*-light.png "$WORK"/raw/*-dark.png; do
    local n; n=$(basename "$f" .png)
    case $n in
      phone-*) magick "$f" -resize 824x1830 +dither -colors 256 "$OUT/$n.png"; continue ;;
      today-*) W=2400 H=1500 R=20 ;;
      *) W=1600 H=1000 R=14 ;;
    esac
    case $n in *-light) B='#d9d7d0' ;; *) B='#3a3b3e' ;; esac
    magick "$f" -resize "${W}x${H}" \
      \( -size "${W}x${H}" xc:none -fill white -draw "roundrectangle 0,0 $((W - 1)),$((H - 1)) $R,$R" \) -compose DstIn -composite \
      \( -size "${W}x${H}" xc:none -fill none -stroke "$B" -strokewidth 2 -draw "roundrectangle 1,1 $((W - 2)),$((H - 2)) $R,$R" \) \
      -compose Over -composite +dither -colors 256 "$OUT/$n.png"
  done
  (cd "$REPO" && python3 docs/brand/compose.py)
}

case ${1:-all} in
  all) build; seed; desktop light; desktop dark; phone light; phone dark; process; stop all ;;
  build) build ;;
  seed) seed ;;
  desktop) desktop "${2:?light or dark}" ;;
  phone) phone "${2:?light or dark}" ;;
  process) process ;;
  stop) stop all ;;
  *) echo "usage: $0 [all|build|seed|desktop THEME|phone THEME|process|stop]" >&2; exit 2 ;;
esac
