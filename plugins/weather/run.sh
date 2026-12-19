#!/bin/sh
# Uses wttr.in; silently produces no row when offline or curl is unavailable.
command -v curl >/dev/null 2>&1 || exit 0
city="${OPENFETCH_WEATHER_CITY:-}"
if [ -n "$city" ]; then
  out=$(curl -fsS -m 4 --get "https://wttr.in/$(printf '%s' "$city" | sed 's/ /%20/g')" --data-urlencode "format=%l: %C %t" 2>/dev/null) || exit 0
else
  out=$(curl -fsS -m 4 "https://wttr.in/?format=%l:+%C+%t" 2>/dev/null) || exit 0
fi
out=$(printf '%s' "$out" | tr -s ' ' | tr -d '\r' | head -n 1)
[ -n "$out" ] && echo "Weather: $out"
exit 0
