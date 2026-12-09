// The peer of tests/drivers/http_proxy_language.neo: an HTTP origin, an HTTPS
// origin (HTTP/2 and HTTP/1.1), a forward proxy and a name server, all on
// 127.0.0.1. It prints "port ORIGIN TLS PROXY DNS" and, when its stdin closes,
// what the proxy and the name server saw, one line each, then "done".
//
//	http_proxy_peer -cert leaf.pem -key leaf.key [-user NAME:PASSWORD]
//
// The proxy forwards requests in absolute form (adding "Via: 1.1 peer") and
// opens CONNECT tunnels to the TLS origin's port only; with -user it answers
// 407 unless Proxy-Authorization carries those Basic credentials. The origins
// answer /hello with what they saw, /redirect with a redirect to the TLS
// origin's /hello, and /plain with a redirect to the HTTP origin's /hello.
//
// The name server answers A queries: cached.test (TTL 300), short.test (TTL 1),
// alias.test (a CNAME with TTL 2 to cached.test) and six.test (no A record, one
// AAAA record); every other name does not exist.
package main

import (
	"crypto/tls"
	"encoding/base64"
	"flag"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"strings"
	"sync"
)

var (
	mu    sync.Mutex
	notes []string
)

func note(format string, args ...any) {
	mu.Lock()
	notes = append(notes, fmt.Sprintf(format, args...))
	mu.Unlock()
}

func listen() net.Listener {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		fmt.Println("error", err)
		os.Exit(1)
	}
	return ln
}

func port(ln net.Listener) int { return ln.Addr().(*net.TCPAddr).Port }

func origin(kind string, plainPort, tlsPort *int) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		switch r.URL.Path {
		case "/redirect":
			http.Redirect(w, r, fmt.Sprintf("https://localhost:%d/hello", *tlsPort), http.StatusFound)
		case "/plain":
			http.Redirect(w, r, fmt.Sprintf("http://localhost:%d/hello", *plainPort), http.StatusFound)
		case "/hello":
			fmt.Fprintf(w, "%s %s %s via=%s proxy-auth=%s body=%s", kind, r.Method, r.Proto, r.Header.Get("Via"), r.Header.Get("Proxy-Authorization"), body)
		default:
			http.NotFound(w, r)
		}
	})
}

func allowed(r *http.Request, user string) bool {
	if user == "" {
		return true
	}
	return r.Header.Get("Proxy-Authorization") == "Basic "+base64.StdEncoding.EncodeToString([]byte(user))
}

func proxy(user string, tlsPort *int) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		auth := "none"
		if r.Header.Get("Proxy-Authorization") != "" {
			auth = "sent"
		}
		if !allowed(r, user) {
			note("proxy %s auth=%s -> 407", r.Method, auth)
			w.Header().Set("Proxy-Authenticate", `Basic realm="peer"`)
			http.Error(w, "proxy authentication required", http.StatusProxyAuthRequired)
			return
		}
		if r.Method == http.MethodConnect {
			if r.RequestURI != fmt.Sprintf("localhost:%d", *tlsPort) {
				note("proxy CONNECT %s auth=%s -> 403", strings.Split(r.RequestURI, ":")[0], auth)
				http.Error(w, "tunnel refused", http.StatusForbidden)
				return
			}
			up, err := net.Dial("tcp", fmt.Sprintf("127.0.0.1:%d", *tlsPort))
			if err != nil {
				http.Error(w, err.Error(), http.StatusBadGateway)
				return
			}
			conn, _, err := w.(http.Hijacker).Hijack()
			if err != nil {
				up.Close()
				return
			}
			note("proxy CONNECT origin auth=%s -> 200", auth)
			conn.Write([]byte("HTTP/1.1 200 Connection established\r\n\r\n"))
			go func() { io.Copy(up, conn); up.(*net.TCPConn).CloseWrite() }()
			io.Copy(conn, up)
			conn.Close()
			up.Close()
			return
		}
		if !r.URL.IsAbs() {
			note("proxy %s %s -> 400 (not in absolute form)", r.Method, r.RequestURI)
			http.Error(w, "absolute form required", http.StatusBadRequest)
			return
		}
		out, _ := http.NewRequest(r.Method, r.URL.String(), r.Body)
		out.Header = r.Header.Clone()
		out.Header.Del("Proxy-Authorization")
		out.Header.Set("Via", "1.1 peer")
		res, err := http.DefaultTransport.RoundTrip(out)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadGateway)
			return
		}
		defer res.Body.Close()
		note("proxy %s %s auth=%s -> %d", r.Method, r.URL.Path, auth, res.StatusCode)
		for name, values := range res.Header {
			for _, value := range values {
				w.Header().Add(name, value)
			}
		}
		w.WriteHeader(res.StatusCode)
		io.Copy(w, res.Body)
	})
}

// name reads a DNS name at off, without compression (queries carry none).
func name(m []byte, off int) (string, int) {
	var labels []string
	for off < len(m) && m[off] != 0 {
		n := int(m[off])
		if off+1+n > len(m) {
			return "", len(m)
		}
		labels = append(labels, string(m[off+1:off+1+n]))
		off += 1 + n
	}
	return strings.ToLower(strings.Join(labels, ".")), off + 1
}

func wire(n string) []byte {
	var out []byte
	for _, label := range strings.Split(n, ".") {
		out = append(out, byte(len(label)))
		out = append(out, label...)
	}
	return append(out, 0)
}

func record(owner string, kind int, ttl int, data []byte) []byte {
	out := wire(owner)
	out = append(out, byte(kind>>8), byte(kind), 0, 1, byte(ttl>>24), byte(ttl>>16), byte(ttl>>8), byte(ttl), byte(len(data)>>8), byte(len(data)))
	return append(out, data...)
}

func names(conn net.PacketConn) {
	buf := make([]byte, 1500)
	for {
		n, from, err := conn.ReadFrom(buf)
		if err != nil {
			return
		}
		if n < 17 {
			continue
		}
		q := append([]byte(nil), buf[:n]...)
		host, end := name(q, 12)
		if end+4 > len(q) {
			continue
		}
		kind := int(q[end])<<8 | int(q[end+1])
		question := q[12 : end+4]
		var answers [][]byte
		code := 0
		four := []byte{127, 0, 0, 1}
		six := make([]byte, 16)
		six[15] = 1
		switch {
		case host == "cached.test" && kind == 1:
			answers = append(answers, record(host, 1, 300, four))
		case host == "short.test" && kind == 1:
			answers = append(answers, record(host, 1, 1, four))
		case host == "alias.test" && kind == 1:
			answers = append(answers, record(host, 5, 2, wire("cached.test")), record("cached.test", 1, 300, four))
		case host == "six.test" && kind == 28:
			answers = append(answers, record(host, 28, 60, six))
		case host == "six.test" || host == "cached.test" || host == "short.test" || host == "alias.test":
		default:
			code = 3
		}
		note("dns %s %d", host, kind)
		reply := []byte{q[0], q[1], 0x81, byte(0x80 | code), 0, 1, 0, byte(len(answers)), 0, 0, 0, 0}
		reply = append(reply, question...)
		for _, a := range answers {
			reply = append(reply, a...)
		}
		conn.WriteTo(reply, from)
	}
}

func main() {
	cert := flag.String("cert", "", "certificate chain (PEM)")
	key := flag.String("key", "", "private key (PEM)")
	user := flag.String("user", "", "NAME:PASSWORD the proxy requires")
	flag.Parse()
	pair, err := tls.LoadX509KeyPair(*cert, *key)
	if err != nil {
		fmt.Println("error", err)
		os.Exit(1)
	}
	plain, secure, forward := listen(), listen(), listen()
	plainPort, tlsPort := port(plain), port(secure)
	dns, err := net.ListenPacket("udp", "127.0.0.1:0")
	if err != nil {
		fmt.Println("error", err)
		os.Exit(1)
	}
	go http.Serve(plain, origin("http", &plainPort, &tlsPort))
	server := &http.Server{Handler: origin("https", &plainPort, &tlsPort), TLSConfig: &tls.Config{Certificates: []tls.Certificate{pair}}}
	go server.ServeTLS(secure, "", "")
	go http.Serve(forward, proxy(*user, &tlsPort))
	go names(dns)
	fmt.Printf("port %d %d %d %d\n", plainPort, tlsPort, port(forward), dns.LocalAddr().(*net.UDPAddr).Port)
	io.Copy(io.Discard, os.Stdin)
	mu.Lock()
	for _, line := range notes {
		fmt.Println(line)
	}
	mu.Unlock()
	fmt.Println("done")
}
