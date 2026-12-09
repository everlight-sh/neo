// The HTTP/2 server of the multiplexing benchmark (Go net/http over TLS, ALPN h2):
// server -cert LEAF.pem -key LEAF.key [-port N]. It prints "port N plain M": N is
// TLS, M the same handlers over plain TCP (HTTP/2 with prior knowledge). It serves
//
//	/small  13 bytes
//	/1m     1 MiB with a Content-Length
//	/conns  how many connections it has accepted
package main

import (
	"flag"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"strconv"
	"sync/atomic"
)

func main() {
	cert := flag.String("cert", "", "certificate chain (PEM)")
	key := flag.String("key", "", "private key (PEM)")
	port := flag.Int("port", 0, "port (0: any)")
	flag.Parse()
	big := make([]byte, 1<<20)
	for i := range big {
		big[i] = byte(i % 251)
	}
	var conns atomic.Int64
	mux := http.NewServeMux()
	mux.HandleFunc("/small", func(w http.ResponseWriter, r *http.Request) { io.WriteString(w, "Hello, World!") })
	mux.HandleFunc("/1m", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Length", strconv.Itoa(len(big)))
		w.Write(big)
	})
	mux.HandleFunc("/conns", func(w http.ResponseWriter, r *http.Request) { fmt.Fprint(w, conns.Load()) })
	ln, err := net.Listen("tcp", "127.0.0.1:"+strconv.Itoa(*port))
	if err != nil {
		log.Fatal(err)
	}
	server := &http.Server{Handler: mux, ConnState: func(c net.Conn, state http.ConnState) {
		if state == http.StateNew {
			conns.Add(1)
		}
	}}
	plain, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		log.Fatal(err)
	}
	var protocols http.Protocols
	protocols.SetHTTP1(true)
	protocols.SetUnencryptedHTTP2(true)
	clear := &http.Server{Handler: mux, Protocols: &protocols, ConnState: server.ConnState}
	go func() { log.Fatal(clear.Serve(plain)) }()
	fmt.Printf("port %d plain %d\n", ln.Addr().(*net.TCPAddr).Port, plain.Addr().(*net.TCPAddr).Port)
	log.Fatal(server.ServeTLS(ln, *cert, *key))
}
