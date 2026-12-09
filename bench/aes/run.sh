#!/bin/bash
# AES-128-GCM, Neo's std:aes against Go's crypto/cipher, by CPU time:
#   NEO_BUILD="neo build" bench/aes/run.sh WORKDIR
# NEO_BUILD is the command that builds FILE.neo with "-o OUT" (default: neo build).
# Each line seals or opens records of one size until about 9.8 GB (16 KiB and
# 1 MiB records) or 0.5 GB (256-byte records) have gone through, and prints
# user + system seconds, the least of three runs. "Neo" and "Go" expand the key
# for every record; "Neo kept" and "Go kept" keep one prepared key, as std:tls
# and crypto/tls do.
set -e
here=$(cd "$(dirname "$0")" && pwd); work=${1:?work directory}
mkdir -p "$work"; cd "$work"
${NEO_BUILD:-neo build} "$here/gcm.neo" -o "$work/gcm-neo"
cp "$here/gcm.go" main.go
GOWORK=off CGO_ENABLED=0 go build -trimpath -o gcm-go main.go
cpu() { best=; for run in 1 2 3; do
    t=$( { /usr/bin/time -f "%U %S" "$@" > /dev/null; } 2>&1 | awk '{printf "%.2f", $1+$2}')
    if [ -z "$best" ] || awk -v a=$t -v b=$best 'BEGIN{exit !(a<b)}'; then best=$t; fi
  done; echo $best; }
printf '%-18s %8s %8s %9s %8s %8s %10s\n' "record, direction" Neo Go "Neo kept" "Go kept" Go/Neo "kept/kept"
for spec in "16384 600000" "1048576 9400" "256 2000000" "64 4000000"; do
  set -- $spec
  for mode in 0 1; do
    neo=$(cpu ./gcm-neo $1 $2 $mode); go=$(cpu ./gcm-go $1 $2 $mode)
    nkept=$(cpu ./gcm-neo $1 $2 $((mode+2))); kept=$(cpu ./gcm-go $1 $2 $((mode+2)))
    printf '%-18s %8s %8s %9s %8s %8s %10s\n' "$1 $([ $mode = 0 ] && echo seal || echo open)" $neo $go $nkept $kept \
      $(awk -v a=$go -v b=$neo 'BEGIN{printf "%.2f", a/b}') $(awk -v a=$kept -v b=$nkept 'BEGIN{printf "%.2f", a/b}')
  done
done
