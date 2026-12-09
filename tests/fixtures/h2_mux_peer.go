// An HTTP/2 test server for tests/drivers/h2_mux_language.neo (multiplexed streams
// of std:http2): h2_mux_peer -cert LEAF.pem -key LEAF.key [-max N] [-raw NAME].
// It prints "port N", serves TLS with ALPN h2 on 127.0.0.1 and, when its stdin
// closes, prints one "error ..." line for each failed expectation and "done".
//
// Without -raw it is Go's net/http (-max sets SETTINGS_MAX_CONCURRENT_STREAMS):
//
//	/delay?ms=N&tag=T    T, after N milliseconds
//	/blob?size=N&seed=S  N bytes with a Content-Length (byte i is (i+S) mod 251)
//	/stream?size=N&seed=S  the same in flushed 10000-byte pieces, no Content-Length
//	/echo                the request body, as it arrives
//	/sum                 "LENGTH SHA256" of the request body
//	/reset?after=N       N bytes of a longer body, then RST_STREAM
//	/goaway              "bye" with Connection: close, which sends GOAWAY
//	/stall               nothing, until the client goes away
//	/peak                the most handlers that ran at once
//
// With -raw NAME it speaks frames by hand, one scripted scenario per connection
// (see scenario); requests after the script get "plain".
package main

import (
	"bufio"
	"crypto/sha256"
	"crypto/tls"
	"encoding/binary"
	"flag"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"strconv"
	"sync"
	"sync/atomic"
	"time"
)

var (
	notesMu sync.Mutex
	notes   []string
)

func failed(format string, args ...any) {
	notesMu.Lock()
	notes = append(notes, "error "+fmt.Sprintf(format, args...))
	notesMu.Unlock()
}

func pattern(n, seed int) []byte {
	b := make([]byte, n)
	for i := range b {
		b[i] = byte((i + seed) % 251)
	}
	return b
}

func number(r *http.Request, name string) int {
	n, _ := strconv.Atoi(r.URL.Query().Get(name))
	return n
}

func serveHTTP(ln net.Listener, cert, key string, max int) {
	var active, peak atomic.Int64
	mux := http.NewServeMux()
	mux.HandleFunc("/delay", func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(time.Duration(number(r, "ms")) * time.Millisecond)
		io.WriteString(w, r.URL.Query().Get("tag"))
	})
	mux.HandleFunc("/blob", func(w http.ResponseWriter, r *http.Request) {
		body := pattern(number(r, "size"), number(r, "seed"))
		w.Header().Set("Content-Length", strconv.Itoa(len(body)))
		w.Write(body)
	})
	mux.HandleFunc("/stream", func(w http.ResponseWriter, r *http.Request) {
		body := pattern(number(r, "size"), number(r, "seed"))
		for at := 0; at < len(body); at += 10000 {
			w.Write(body[at:min(at+10000, len(body))])
			w.(http.Flusher).Flush()
		}
	})
	mux.HandleFunc("/echo", func(w http.ResponseWriter, r *http.Request) { io.Copy(w, r.Body) })
	mux.HandleFunc("/sum", func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		fmt.Fprintf(w, "%d %x", len(body), sha256.Sum256(body))
	})
	mux.HandleFunc("/reset", func(w http.ResponseWriter, r *http.Request) {
		n := number(r, "after")
		w.Header().Set("Content-Length", strconv.Itoa(2*n))
		w.Write(pattern(n, 0))
		w.(http.Flusher).Flush()
		time.Sleep(100 * time.Millisecond)
		panic(http.ErrAbortHandler)
	})
	mux.HandleFunc("/goaway", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Connection", "close")
		io.WriteString(w, "bye")
	})
	mux.HandleFunc("/stall", func(w http.ResponseWriter, r *http.Request) { <-r.Context().Done() })
	mux.HandleFunc("/peak", func(w http.ResponseWriter, r *http.Request) { fmt.Fprint(w, peak.Load()) })
	counted := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		now := active.Add(1)
		for {
			seen := peak.Load()
			if now <= seen || peak.CompareAndSwap(seen, now) {
				break
			}
		}
		defer active.Add(-1)
		mux.ServeHTTP(w, r)
	})
	server := &http.Server{Handler: counted, ErrorLog: nil}
	if max > 0 {
		server.HTTP2 = &http.HTTP2Config{MaxConcurrentStreams: max}
	}
	server.ServeTLS(ln, cert, key)
}

// ---- frames by hand ----

type gone struct{}

type raw struct {
	c       net.Conn
	in      *bufio.Reader
	open    map[uint32]bool   // requests not answered yet
	ended   map[uint32]bool   // requests whose END_STREAM arrived
	body    map[uint32]int    // request body bytes
	credit  map[uint32]int    // what a request body may still send
	resets  map[uint32]uint32 // RST_STREAM from the client, by stream
	order   []uint32          // request streams as they arrived
	window  int               // the initial stream window this server announced
	maxOpen int               // SETTINGS_MAX_CONCURRENT_STREAMS it announced, or 0
	plain   bool              // answer complete requests with "plain"
	last    uint32
}

func frame(kind, flags byte, stream uint32, payload []byte) []byte {
	out := []byte{byte(len(payload) >> 16), byte(len(payload) >> 8), byte(len(payload)), kind, flags}
	return append(binary.BigEndian.AppendUint32(out, stream), payload...)
}

func u32(values ...uint32) []byte {
	var out []byte
	for _, v := range values {
		out = binary.BigEndian.AppendUint32(out, v)
	}
	return out
}

func settings(pairs ...uint32) []byte {
	var out []byte
	for i := 0; i+1 < len(pairs); i += 2 {
		out = binary.BigEndian.AppendUint16(out, uint16(pairs[i]))
		out = binary.BigEndian.AppendUint32(out, pairs[i+1])
	}
	return frame(4, 0, 0, out)
}

// literal is a header field as a literal without indexing, with a new name.
func literal(name, value string) []byte {
	return append(append(append([]byte{0, byte(len(name))}, name...), byte(len(value))), value...)
}

func (r *raw) send(frames ...[]byte) {
	var all []byte
	for _, f := range frames {
		all = append(all, f...)
	}
	if _, err := r.c.Write(all); err != nil {
		panic(gone{})
	}
}

// headers and data are a response's frames; ok is ":status: 200".
var ok = []byte{0x88}

func (r *raw) headers(stream uint32, end bool) []byte {
	flags := byte(4)
	if end {
		flags |= 1
		delete(r.open, stream)
	}
	return frame(1, flags, stream, ok)
}

func (r *raw) data(stream uint32, body string, end bool) []byte {
	flags := byte(0)
	if end {
		flags = 1
		delete(r.open, stream)
	}
	return frame(0, flags, stream, []byte(body))
}

func (r *raw) respond(stream uint32, body string) {
	r.send(r.headers(stream, false), r.data(stream, body, true))
}

// read handles one frame from the client.
func (r *raw) read() {
	head := make([]byte, 9)
	if _, err := io.ReadFull(r.in, head); err != nil {
		panic(gone{})
	}
	payload := make([]byte, int(head[0])<<16|int(head[1])<<8|int(head[2]))
	if _, err := io.ReadFull(r.in, payload); err != nil {
		panic(gone{})
	}
	kind, flags, stream := head[3], head[4], binary.BigEndian.Uint32(head[5:])&0x7fffffff
	switch kind {
	case 0:
		r.body[stream] += len(payload)
		r.credit[stream] -= len(payload)
		if r.credit[stream] < 0 {
			failed("stream %d sent %d bytes past its window", stream, -r.credit[stream])
		}
	case 1:
		if flags&4 == 0 || stream%2 == 0 || stream <= r.last {
			failed("HEADERS on stream %d after %d, flags %d", stream, r.last, flags)
		}
		r.last = stream
		r.open[stream] = true
		r.credit[stream] = r.window
		r.order = append(r.order, stream)
		if r.maxOpen > 0 && len(r.open) > r.maxOpen {
			failed("%d streams open, more than SETTINGS_MAX_CONCURRENT_STREAMS %d", len(r.open), r.maxOpen)
		}
	case 3:
		r.resets[stream] = binary.BigEndian.Uint32(payload)
		delete(r.open, stream)
	case 4:
		if flags&1 == 0 {
			r.send(frame(4, 1, 0, nil))
		}
	case 6:
		if flags&1 == 0 {
			r.send(frame(6, 1, 0, payload))
		}
	}
	if (kind == 0 || kind == 1) && flags&1 != 0 {
		r.ended[stream] = true
		if r.plain && r.open[stream] {
			r.respond(stream, "plain")
		}
	}
}

func (r *raw) until(done func() bool) {
	for !done() {
		r.read()
	}
}

// requests waits until n requests have arrived completely.
func (r *raw) requests(n int) {
	r.until(func() bool { return len(r.ended) >= n })
}

// scenario is one connection's script. Streams are the client's 1, 3, 5, ...
//
//	interleave  3 requests; frames of the three responses alternate, with padding,
//	            priority, CONTINUATION and a PING in between; they end 5, 1, 3
//	rst         3 requests; stream 3 is reset mid-body (code 2), 5 and 1 complete
//	goaway      4 requests; GOAWAY with last stream 3, then 1 and 3 complete
//	window      initial window 1000; a request (answered "first", so that the client
//	            has the SETTINGS), then 2 with 3000-byte bodies. Stream 5 gets credit
//	            first and is answered while stream 3 waits; stream 3 then gets 1000
//	            by WINDOW_UPDATE and 1000 by a SETTINGS change
//	max         SETTINGS_MAX_CONCURRENT_STREAMS 2; 6 requests, each answered when
//	            another is open beside it
//	uppercase   2 requests; stream 1's response has an uppercase field name (the
//	            client must reset it with PROTOCOL_ERROR), stream 3 completes
//	length      2 requests; stream 1's body is shorter than its content-length
//	bad-window, idle-data, big-frame, interrupted, bad-hpack
//	            2 requests; one response starts, then a connection error
//	cut         2 requests; one response starts, then the connection closes
func (r *raw) scenario(name string) {
	first := []uint32{}
	switch name {
	case "window":
		r.window = 1000
		first = []uint32{4, 1000}
	case "max":
		r.maxOpen = 2
		first = []uint32{3, 2}
	}
	preface := make([]byte, 24)
	if _, err := io.ReadFull(r.in, preface); err != nil || string(preface) != "PRI * HTTP/2.0\r\n\r\nSM\r\n\r\n" {
		failed("no HTTP/2 preface")
		panic(gone{})
	}
	r.send(settings(first...))
	switch name {
	case "interleave":
		r.requests(3)
		block := append(append([]byte{}, ok...), literal("x-neo-part", "continued")...)
		r.send(frame(1, 4|8|32, 1, append(append([]byte{4, 0, 0, 0, 0, 15}, ok...), 0, 0, 0, 0)),
			frame(1, 0, 3, block[:3]), frame(9, 0, 3, block[3:9]), frame(9, 4, 3, block[9:]),
			r.headers(5, false), r.data(5, "five-a", false), frame(6, 0, 0, []byte("neo-ping")),
			frame(0, 8, 1, append(append([]byte{5}, "one-a"...), 0, 0, 0, 0, 0)), r.data(3, "three", false),
			r.data(5, "five-b", true), r.data(1, "one-b", true), r.data(3, "", true))
	case "rst":
		r.requests(3)
		r.send(r.headers(1, false), r.headers(3, false), r.headers(5, false), r.data(3, "partial", false), r.data(1, "one", false),
			frame(3, 0, 3, u32(2)), r.data(5, "five", true), r.data(1, "-more", true))
		delete(r.open, 3)
	case "goaway":
		r.requests(4)
		r.send(frame(7, 0, 0, u32(3, 0)), r.headers(1, false), r.data(1, "one", true), r.headers(3, false), r.data(3, "three", true))
		r.until(func() bool { return false })
	case "window":
		r.requests(1)
		r.respond(1, "first")
		r.until(func() bool { return r.body[3] >= 1000 && r.body[5] >= 1000 })
		r.credit[5] += 2000
		r.send(frame(8, 0, 5, u32(2000)))
		r.until(func() bool { return r.ended[5] })
		if r.body[3] != 1000 {
			failed("stream 3 sent %d bytes with a window of 1000", r.body[3])
		}
		r.respond(5, fmt.Sprintf("five:%d", r.body[5]))
		r.credit[3] += 1000
		r.send(frame(8, 0, 3, u32(1000)))
		r.until(func() bool { return r.body[3] >= 2000 })
		r.credit[3] += 1000
		r.window = 2000
		r.send(settings(4, 2000))
		r.until(func() bool { return r.ended[3] })
		r.respond(3, fmt.Sprintf("three:%d", r.body[3]))
	case "max":
		for answered := 0; answered < 6; {
			r.read()
			for len(r.open) >= 2 || (len(r.open) == 1 && len(r.order) == 6) {
				oldest := uint32(0)
				for stream := range r.open {
					if oldest == 0 || stream < oldest {
						oldest = stream
					}
				}
				if !r.ended[oldest] {
					break
				}
				r.respond(oldest, fmt.Sprintf("s%d", oldest))
				answered++
			}
		}
	case "uppercase":
		r.requests(2)
		r.send(frame(1, 4, 1, append(append([]byte{}, ok...), literal("X-Neo-Upper", "no")...)), r.headers(3, false), r.data(3, "three", true))
		r.plain = true
		r.until(func() bool { _, reset := r.resets[1]; return reset })
		if r.resets[1] != 1 {
			failed("stream 1 was reset with code %d, not PROTOCOL_ERROR", r.resets[1])
		}
	case "length":
		r.requests(2)
		r.send(frame(1, 4, 1, append(append([]byte{}, ok...), literal("content-length", "5")...)), r.data(1, "abc", true),
			frame(1, 4, 3, append(append([]byte{}, ok...), literal("content-length", "5")...)), r.data(3, "three", true))
	case "bad-window":
		r.requests(2)
		r.send(r.headers(1, false), frame(8, 0, 0, u32(0)))
	case "idle-data":
		r.requests(2)
		r.send(r.headers(1, false), frame(0, 0, 99, []byte("x")))
	case "big-frame":
		r.requests(2)
		r.send(r.headers(1, false), []byte{0, 0x4e, 0x20, 0, 0, 0, 0, 0, 3}, make([]byte, 20000))
	case "interrupted":
		r.requests(2)
		r.send(frame(1, 0, 1, ok), r.data(3, "x", false))
	case "bad-hpack":
		r.requests(2)
		r.send(r.headers(3, false), frame(1, 4, 1, []byte{0xff, 0xff, 0xff, 0xff, 0xff, 0xff}))
	case "cut":
		r.requests(2)
		r.send(r.headers(1, false), r.data(1, "part", false))
		panic(gone{})
	default:
		failed("unknown scenario %q", name)
	}
	r.plain = true
	r.until(func() bool { return false })
}

func serveRaw(ln net.Listener, cert, key, name string) {
	pair, err := tls.LoadX509KeyPair(cert, key)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}
	cfg := &tls.Config{Certificates: []tls.Certificate{pair}, NextProtos: []string{"h2"}}
	for {
		conn, err := ln.Accept()
		if err != nil {
			return
		}
		go func() {
			defer conn.Close()
			defer func() {
				if r := recover(); r != nil {
					if _, quiet := r.(gone); !quiet {
						failed("raw: %v", r)
					}
				}
			}()
			c := tls.Server(conn, cfg)
			conn.SetDeadline(time.Now().Add(60 * time.Second))
			if err := c.Handshake(); err != nil {
				return
			}
			if c.ConnectionState().NegotiatedProtocol != "h2" {
				failed("ALPN did not select h2")
				return
			}
			r := &raw{c: c, in: bufio.NewReader(c), open: map[uint32]bool{}, ended: map[uint32]bool{}, body: map[uint32]int{},
				credit: map[uint32]int{}, resets: map[uint32]uint32{}, window: 65535}
			r.scenario(name)
		}()
	}
}

func main() {
	cert := flag.String("cert", "", "certificate chain (PEM)")
	key := flag.String("key", "", "private key (PEM)")
	max := flag.Int("max", 0, "SETTINGS_MAX_CONCURRENT_STREAMS of the net/http server")
	script := flag.String("raw", "", "scripted scenario instead of net/http")
	flag.Parse()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}
	fmt.Printf("port %d\n", ln.Addr().(*net.TCPAddr).Port)
	if *script != "" {
		go serveRaw(ln, *cert, *key, *script)
	} else {
		go serveHTTP(ln, *cert, *key, *max)
	}
	io.Copy(io.Discard, os.Stdin)
	notesMu.Lock()
	for _, note := range notes {
		fmt.Println(note)
	}
	fmt.Println("done")
}
