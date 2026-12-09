#!/bin/bash
# Neo's TLS 1.3 server against Go's crypto/tls, the same Go client driving both:
#   NEO_BUILD="neo build" bench/tls/run.sh WORKDIR [SECONDS] [MIB] [ROUNDS]
# NEO_BUILD is the command that builds FILE.neo with "-o OUT" (default: neo build).
# The server is pinned to CPU 0 and the client to CPU 1; each number is the best
# of ROUNDS (3) runs. Besides handshakes per second, which include the client's
# own work, it prints the server's CPU time for each handshake (user + system,
# from /proc/PID/stat) and for the bulk transfer.
set -e
here=$(cd "$(dirname "$0")" && pwd); work=${1:?work directory}; seconds=${2:-5}; mib=${3:-256}; rounds=${4:-3}
mkdir -p "$work"; cd "$work"
${NEO_BUILD:-neo build} "$here/server.neo" -o "$work/server-neo"
GOWORK=off CGO_ENABLED=0 go build -trimpath -o server-go "$here/server.go"
GOWORK=off CGO_ENABLED=0 go build -trimpath -o client "$here/client.go"
if [ ! -f leaf.pem ]; then
  openssl req -new -x509 -newkey ec -pkeyopt ec_paramgen_curve:P-256 -nodes -keyout ca.key -out ca.pem -subj "/CN=Bench Root" -days 30 \
    -addext basicConstraints=critical,CA:TRUE -addext keyUsage=critical,keyCertSign 2>/dev/null
  openssl req -new -newkey ec -pkeyopt ec_paramgen_curve:P-256 -nodes -keyout leaf.key -out leaf.csr -subj "/CN=localhost" 2>/dev/null
  printf 'basicConstraints=critical,CA:FALSE\nkeyUsage=critical,digitalSignature\nextendedKeyUsage=serverAuth\nsubjectAltName=DNS:localhost\n' > extensions
  openssl x509 -req -in leaf.csr -CA ca.pem -CAkey ca.key -CAcreateserial -out leaf.pem -days 30 -sha256 -extfile extensions 2>/dev/null
fi
ticks=$(getconf CLK_TCK)
cpu() { awk '{print $14+$15}' /proc/$1/stat; }
# measure NAME PORT: prints one line per round and metric
measure() {
  name=$1; port=$2
  taskset -c 0 ./server-$name leaf.pem leaf.key $port > server-$name.out 2> server-$name.err &
  pid=$!
  for i in $(seq 100); do grep -q ready server-$name.out 2>/dev/null && break; sleep 0.05; done
  for round in $(seq $rounds); do
    before=$(cpu $pid)
    line=$(taskset -c 1 ./client -ca ca.pem -port $port -mode handshake -seconds $seconds)
    after=$(cpu $pid)
    count=$(echo "$line" | awk '{print $2}')
    echo "$name handshake round $round: $line server_cpu_us_per_handshake $(awk -v a=$before -v b=$after -v n=$count -v t=$ticks 'BEGIN{printf "%.1f", (b-a)*1000000/t/(n+20)}')"
  done
  for round in $(seq $rounds); do
    before=$(cpu $pid)
    line=$(taskset -c 1 ./client -ca ca.pem -port $port -mode bulk -mib $mib)
    after=$(cpu $pid)
    echo "$name bulk round $round: $line server_cpu_seconds $(awk -v a=$before -v b=$after -v t=$ticks 'BEGIN{printf "%.2f", (b-a)/t}')"
  done
  kill $pid; wait $pid 2>/dev/null || true
  [ -s server-$name.err ] && { echo "$name server errors:"; head -5 server-$name.err; }
  return 0
}
measure neo 18443 | tee neo.txt
measure go 18444 | tee go.txt
best() { grep "$1" $2 | awk -v f="$3" '{for(i=1;i<NF;i++) if($i==f && $(i+1)+0>m) m=$(i+1)+0} END{print m}'; }
least() { grep "$1" $2 | awk -v f="$3" 'BEGIN{m=1e18} {for(i=1;i<NF;i++) if($i==f && $(i+1)+0<m) m=$(i+1)+0} END{print m}'; }
least_last() { grep "$1" $2 | awk 'BEGIN{m=1e18} {if($NF+0<m) m=$NF+0} END{print m}'; }
echo
printf '%-34s %12s %12s %8s\n' "best of $rounds" Neo Go Neo/Go
row() { printf '%-34s %12s %12s %8s\n' "$1" "$2" "$3" "$(awk -v a=$2 -v b=$3 'BEGIN{printf "%.2f", a/b}')"; }
row "handshakes/s" $(best handshake neo.txt per_second) $(best handshake go.txt per_second)
row "server CPU us/handshake (least)" $(least_last handshake neo.txt) $(least_last handshake go.txt)
row "upload MiB/s (server reads)" $(best bulk neo.txt up_mib_per_second) $(best bulk go.txt up_mib_per_second)
row "download MiB/s (server writes)" $(best bulk neo.txt down_mib_per_second) $(best bulk go.txt down_mib_per_second)
row "server CPU s, bulk (least)" $(least_last bulk neo.txt) $(least_last bulk go.txt)
