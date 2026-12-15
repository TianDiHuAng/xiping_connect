#!/bin/sh
set -eu
test "$(sh virtual.sh --check 1080x1920)" = '1080x1920'
test "$(sh virtual.sh --check 1920x1080)" = '1920x1080'
for invalid in '-1x0' '1600' '4097x3500' '800x600 -ac' '0x720' '800x60'; do
  if sh virtual.sh --check "$invalid" 2>/dev/null; then exit 1; fi
done
echo 'Virtual desktop dimensions verified'
