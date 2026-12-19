#!/bin/sh
# Reports the git branch and dirty state for the directory OpenFetch was launched from.
dir="${OPENFETCH_CWD:-.}"
git -C "$dir" rev-parse --is-inside-work-tree >/dev/null 2>&1 || exit 0
branch=$(git -C "$dir" branch --show-current 2>/dev/null)
[ -z "$branch" ] && branch=$(git -C "$dir" rev-parse --short HEAD 2>/dev/null)
changed=$(git -C "$dir" status --porcelain 2>/dev/null | wc -l | tr -d ' ')
if [ "$changed" -gt 0 ]; then
  echo "Git: $branch ($changed changed)"
else
  echo "Git: $branch (clean)"
fi
