#!/bin/sh
# Start an isolated, authenticated X display. The local console stays outside it.
set -eu
size=${1:-1920x1080}
if [ "$size" = --check ]; then size=${2:-}; fi
case "$size" in
  *[!0-9x]*|*x*x*|0*|*x0*|x*|*x) echo 'Invalid dimensions' >&2; exit 2;;
  *x*) ;;
  *) exit 2;;
esac
w=${size%x*}; h=${size#*x}
if ! [ "$w" -ge 480 ] || ! [ "$w" -le 4096 ] || ! [ "$h" -ge 480 ] || ! [ "$h" -le 4096 ]; then
  echo 'Width and height must each be 480–4096' >&2; exit 2
fi
if [ "${1:-}" = --check ]; then echo "$size"; exit 0; fi
cd "$(dirname "$0")"
for cmd in Xvfb xvfb-run xauth dbus-run-session xfce4-session xrandr ffmpeg; do
  command -v "$cmd" >/dev/null || { echo "Missing $cmd" >&2; exit 1; }
done
test -x ./qiping || { echo 'Place executable qiping beside virtual.sh' >&2; exit 1; }
unset WAYLAND_DISPLAY SESSION_MANAGER DBUS_SESSION_BUS_ADDRESS
export XDG_SESSION_TYPE=x11
exec xvfb-run -a -s "-screen 0 ${size}x24 -nolisten tcp" dbus-run-session -- sh -ec '
  xfce4-session &
  desktop=$!
  trap "kill $desktop 2>/dev/null || true" EXIT
  ./qiping -no-browser
'
