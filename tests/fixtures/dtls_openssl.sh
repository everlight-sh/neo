#!/bin/sh
# DTLS in tests/fixtures/language_dtls.neo against openssl, as client and as
# server: usage dtls_openssl.sh DIR BINARY PORT1 PORT2. Prints one PASS or FAIL
# line a case. Run by tests/drivers/dtls_language.neo. It uses only sh, openssl,
# awk, sed, cut, head and cat: the suite's tool directory has no grep, tr,
# tail or sleep, so waits are "$live" pause MS.
cd "$1" || exit 1
live=$2
nap() { "$live" pause "$1"; }
# has FILE TEXT: a line of the file contains the text (starts with it when $3 is "start").
has() { awk -v t="$2" -v w="$3" 'BEGIN{f=1} { i=index($0,t); if ((w=="start" && i==1) || (w!="start" && i>0)) f=0 } END{exit f}' "$1"; }
openssl ecparam -name prime256v1 -genkey -noout -out ec.key 2>/dev/null
openssl req -new -x509 -key ec.key -out ec.pem -days 30 -subj /CN=openssl 2>/dev/null
theirs=$(openssl x509 -in ec.pem -noout -fingerprint -sha256 | cut -d= -f2)
options="-cert ec.pem -key ec.key -use_srtp SRTP_AES128_CM_SHA1_80 -keymatexport EXTRACTOR-dtls_srtp -keymatexportlen 60"

"$live" certificate > neo.der
openssl x509 -inform der -in neo.der -out neo.pem 2>/dev/null
if openssl verify -CAfile neo.pem neo.pem >/dev/null 2>&1 && [ "$(openssl x509 -in neo.pem -noout -subject | sed 's/ //g')" = "subject=CN=neo" ]
then echo "PASS openssl reads the generated certificate and verifies its signature"
else echo "FAIL generated certificate: $(openssl verify -CAfile neo.pem neo.pem 2>&1 | awk 'END{print}')"; fi

# One exchange: $1 the Neo output, $2 the openssl output, $3 the case's name.
verdict() {
  ours=$(awk 'index($0,"keys ")==1 {print $2}' "$1")
  other=$(awk 'index($0,"Keying material:")>0 {sub(/.*: */,""); gsub(/[ \r]/,""); print}' "$2")
  if has "$1" "connected" start && [ -n "$ours" ] && [ "$ours" = "$other" ] && has "$1" "peer $theirs" start && has "$1" "profile 1 extended yes" start &&
     has "$1" "heard [hello from openssl" start && has "$2" "hello from neo" && has "$2" "ECDHE-ECDSA-AES128-GCM-SHA256" && has "$2" "SRTP_AES128_CM_SHA1_80"
  then echo "PASS $3: same SRTP keys, the peer's fingerprint, data both ways"
  else echo "FAIL $3"; cat "$1"; awk '{l=tolower($0)} index(l,"error")>0 || index(l,"alert")>0' "$2" | head -5; fi
}

(nap 3000; echo "hello from openssl"; nap 2000) | openssl s_server -dtls1_2 -accept "$3" $options -verify 1 -naccept 1 > server.txt 2>&1 &
nap 1000
"$live" client "$3" > neo-client.txt
wait
verdict neo-client.txt server.txt "client against openssl s_server"

"$live" server "$4" > neo-server.txt &
nap 1000
(nap 2000; echo "hello from openssl"; nap 2000) | openssl s_client -dtls1_2 -connect "127.0.0.1:$4" $options > client.txt 2>&1
wait
verdict neo-server.txt client.txt "server against openssl s_client"
