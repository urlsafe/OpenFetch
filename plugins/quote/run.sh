#!/bin/sh
# Prints a random programming quote using the simple "Label: Value" protocol.
quotes='Talk is cheap. Show me the code. — Linus Torvalds
Simplicity is prerequisite for reliability. — Edsger W. Dijkstra
Premature optimization is the root of all evil. — Donald Knuth
Make it work, make it right, make it fast. — Kent Beck
Programs must be written for people to read. — Harold Abelson
First, solve the problem. Then write the code. — John Johnson
Deleted code is debugged code. — Jeff Sickel
The best way to predict the future is to invent it. — Alan Kay'
n=$(od -An -N2 -tu2 /dev/urandom 2>/dev/null | tr -d ' ')
[ -z "$n" ] && n=$$
idx=$(( n % 8 + 1 ))
line=$(printf '%s\n' "$quotes" | sed -n "${idx}p")
echo "Quote: $line"
