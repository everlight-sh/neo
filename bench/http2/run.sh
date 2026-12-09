#!/bin/bash
# Multiplexed HTTP/2 clients against one local Go server (bench/http2/server.go):
# Neo (std:http2), Go (net/http) and curl --parallel --http2, over TLS and over
# plain TCP (HTTP/2 with prior knowledge, which leaves the TLS record layer out).
# For each client and workload it prints every run and the best of RUNS by client
# CPU time:
#   small  N GETs of 13 bytes, K in flight on one connection
#   big    ROUNDS times 64 GETs of 1 MiB at once (Neo and Go keep each body whole;
#          curl writes to /dev/null)
# The clients share the machine with the server, so client CPU time (user+sys, from
# /usr/bin/time) is the comparison; requests per second is wall time and includes
# the server's.
#
#   NEO_BUILD='neo build' bench/http2/run.sh [WORK_DIR]
# NEO_BUILD is the command that builds a Neo program: $NEO_BUILD FILE -o OUT.
set -e
here=$(cd "$(dirname "$0")" && pwd)
work=${1:-/tmp/neo-http2-bench}; mkdir -p "$work"; cd "$work"
N=${N:-200000}; K=${K:-100}; ROUNDS=${ROUNDS:-10}; RUNS=${RUNS:-3}
NEO_BUILD=${NEO_BUILD:-neo build}

if [ ! -f ca.der ]; then
  openssl req -new -x509 -newkey rsa:2048 -nodes -keyout ca.key -out ca.pem -subj "/CN=Neo Bench Root" -days 30 -sha256 \
    -addext basicConstraints=critical,CA:TRUE,pathlen:1 -addext keyUsage=critical,keyCertSign,cRLSign 2>/dev/null
  openssl req -new -newkey rsa:2048 -nodes -keyout leaf.key -out leaf.csr -subj /CN=localhost 2>/dev/null
  printf 'basicConstraints=critical,CA:FALSE\nkeyUsage=critical,digitalSignature\nextendedKeyUsage=serverAuth\nsubjectAltName=DNS:localhost,IP:127.0.0.1\n' > ext.cnf
  openssl x509 -req -in leaf.csr -CA ca.pem -CAkey ca.key -CAcreateserial -out leaf.pem -days 30 -sha256 -extfile ext.cnf 2>/dev/null
  openssl x509 -in ca.pem -outform DER -out ca.der
fi
GOWORK=off CGO_ENABLED=0 go build -trimpath -o server "$here/server.go"
GOWORK=off CGO_ENABLED=0 go build -trimpath -o client-go "$here/client.go"
$NEO_BUILD "$here/client.neo" -o client-neo

./server -cert leaf.pem -key leaf.key > server.out 2> server.err &
server=$!; trap 'kill $server 2>/dev/null' EXIT
for i in $(seq 50); do [ -s server.out ] && break; sleep 0.1; done
port=$(head -1 server.out | cut -d' ' -f2); plain=$(head -1 server.out | cut -d' ' -f4)
conns() { curl -s --http2 --cacert ca.pem "https://localhost:$port/conns"; }

# measure LABEL COUNT COMMAND...: RUNS runs; prints each and the one with the least CPU
measure() {
  local label=$1 count=$2 best="" run line wall user sys; shift 2
  for run in $(seq $RUNS); do
    /usr/bin/time -f "%e %U %S" -o time.out "$@" > client.out 2> client.err || { echo "$label FAILED: $(tail -2 client.out client.err)"; return; }
    read wall user sys < time.out
    line=$(awk -v w=$wall -v u=$user -v s=$sys -v c=$count 'BEGIN { cpu=u+s; printf "%.3f wall=%.2fs cpu=%.2fs (user %.2f sys %.2f) %.0f/s %.1f us-cpu/request", cpu, w, cpu, u, s, c/w, cpu*1e6/c }')
    echo "  $label run $run: ${line#* } $(tail -1 client.out)"
    if [ -z "$best" ] || awk -v a="${line%% *}" -v b="${best%% *}" 'BEGIN { exit !(a<b) }'; then best=$line; fi
  done
  echo "$label best: ${best#* }"
}

export NEO_THREADS=1
# workloads LABEL NEO_TRUST GO_TRUST PORT CURL_URL CURL_FLAGS...
workloads() {
  local label=$1 neo_trust=$2 go_trust=$3 at=$4 url=$5 before total; shift 5
  echo "== $label, small: $N GETs of 13 bytes, $K in flight"
  measure neo $N ./client-neo $at $neo_trust small $N $K
  measure go $N ./client-go $at $go_trust small $N $K
  before=$(conns)
  measure curl $N curl -s --parallel --parallel-max $K "$@" -o /dev/null "$url/small?[1-$N]"
  echo "  (curl used $(( ($(conns) - before - 1) / RUNS )) connections a run)"
  total=$((ROUNDS*64))
  echo "== $label, big: $ROUNDS x 64 GETs of 1 MiB at once"
  measure neo $total ./client-neo $at $neo_trust big $ROUNDS 64
  measure go $total ./client-go $at $go_trust big $ROUNDS 64
  before=$(conns)
  measure curl $total curl -s --parallel --parallel-max 64 "$@" -o /dev/null "$url/1m?[1-$total]"
  echo "  (curl used $(( ($(conns) - before - 1) / RUNS )) connections a run)"
}
workloads "TLS" ca.der ca.pem $port "https://localhost:$port" --http2 --cacert ca.pem
workloads "plain TCP (prior knowledge)" - - $plain "http://localhost:$plain" --http2-prior-knowledge
