// The Go client of the multiplexing benchmark: net/http with HTTP/2 over TLS, std only.
//
//	client PORT CA.pem small N K    N GETs of /small, K in flight
//	client PORT CA.pem big ROUNDS K ROUNDS times K GETs of /1m at once
//
// With "-" for CA.pem it speaks HTTP/2 over plain TCP (prior knowledge) instead of TLS.
// Every body is read whole and its length checked. It prints
// "requests=N ok=N bytes=B conns=C ms=T".
package main

import (
	"crypto/tls"
	"crypto/x509"
	"fmt"
	"io"
	"net/http"
	"net/http/httptrace"
	"os"
	"strconv"
	"sync"
	"sync/atomic"
	"time"
)

func main() {
	if len(os.Args) != 6 {
		fmt.Fprintln(os.Stderr, "usage: client PORT CA.pem small|big N K")
		os.Exit(2)
	}
	transport := &http.Transport{MaxIdleConnsPerHost: 1, MaxConnsPerHost: 1}
	origin := "http://localhost:" + os.Args[1]
	if os.Args[2] == "-" {
		transport.Protocols = new(http.Protocols)
		transport.Protocols.SetUnencryptedHTTP2(true)
	} else {
		pem, err := os.ReadFile(os.Args[2])
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(2)
		}
		pool := x509.NewCertPool()
		pool.AppendCertsFromPEM(pem)
		transport.ForceAttemptHTTP2, transport.TLSClientConfig = true, &tls.Config{RootCAs: pool}
		origin = "https://localhost:" + os.Args[1]
	}
	n, _ := strconv.Atoi(os.Args[4])
	k, _ := strconv.Atoi(os.Args[5])
	big := os.Args[3] == "big"
	url, want, total := origin+"/small", 13, n
	if big {
		url, want, total = origin+"/1m", 1<<20, n*k
	}
	client := &http.Client{Transport: transport}
	var ok, bytes, conns, next atomic.Int64
	trace := &httptrace.ClientTrace{GotConn: func(info httptrace.GotConnInfo) {
		if !info.Reused {
			conns.Add(1)
		}
	}}
	get := func() {
		request, _ := http.NewRequest("GET", url, nil)
		response, err := client.Do(request.WithContext(httptrace.WithClientTrace(request.Context(), trace)))
		if err != nil {
			return
		}
		body, err := io.ReadAll(response.Body)
		response.Body.Close()
		if err == nil && response.StatusCode == 200 && response.ProtoMajor == 2 && len(body) == want {
			ok.Add(1)
			bytes.Add(int64(len(body)))
		}
	}
	start := time.Now()
	var wg sync.WaitGroup
	if big {
		for round := 0; round < n; round++ {
			for i := 0; i < k; i++ {
				wg.Add(1)
				go func() { defer wg.Done(); get() }()
			}
			wg.Wait()
		}
	} else {
		for i := 0; i < k; i++ {
			wg.Add(1)
			go func() {
				defer wg.Done()
				for next.Add(1) <= int64(n) {
					get()
				}
			}()
		}
		wg.Wait()
	}
	fmt.Printf("requests=%d ok=%d bytes=%d conns=%d ms=%d\n", total, ok.Load(), bytes.Load(), conns.Load(), time.Since(start).Milliseconds())
	if ok.Load() != int64(total) {
		os.Exit(1)
	}
}
