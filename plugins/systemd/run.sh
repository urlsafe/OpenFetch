#!/bin/sh
# Demonstrates JSON output: {"items":[{"label":"...","value":"..."}]}
command -v systemctl >/dev/null 2>&1 || exit 0
list=$(systemctl --failed --no-legend --no-pager 2>/dev/null) || exit 0
n=$(printf '%s\n' "$list" | sed '/^$/d' | wc -l | tr -d ' ')
if [ "$n" -eq 0 ]; then
  msg="0 failed units"
else
  msg="$n failed unit(s)"
fi
printf '{"items":[{"label":"Systemd","value":"%s"}]}\n' "$msg"
