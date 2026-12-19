#!/bin/sh
# Silently produces no row when offline.
command -v curl >/dev/null 2>&1 || exit 0
ip=$(curl -fsS -m 3 https://api.ipify.org 2>/dev/null) || exit 0
ip=$(printf '%s' "$ip" | tr -d ' \r\n')
case "$ip" in
  *.*.*.*) echo "Public IP: $ip" ;;
esac
exit 0
