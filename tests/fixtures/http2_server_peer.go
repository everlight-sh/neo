// HTTP/2 clients for tests/drivers/http2_server_language.neo, against the
// server of tests/fixtures/http2_server.neo.
//
//	http2_server_peer go PORT [CA.pem]   Go's net/http over one connection:
//	                                     cleartext with prior knowledge, or TLS
//	http2_server_peer raw PORT CASE      frames written by hand, one connection
//
// Prints one "ok ..." line for each thing checked, or "FAIL ..." and exits 1.
package main

import (
	"bytes"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"
)

func fail(format string, args ...any) {
	fmt.Printf("FAIL "+format+"\n", args...)
	os.Exit(1)
}

func must(err error, what string) {
	if err != nil {
		fail("%s: %v", what, err)
	}
}

func pattern(n int) []byte {
	out := make([]byte, n)
	for i := range out {
		out[i] = byte(i % 251)
	}
	return out
}

// ---- Go's net/http ----------------------------------------------------------

func fetch(client *http.Client, method, url string, body []byte, headers map[string]string) (int, []byte, http.Header) {
	request, err := http.NewRequest(method, url, bytes.NewReader(body))
	must(err, "request")
	for name, value := range headers {
		request.Header.Set(name, value)
	}
	response, err := client.Do(request)
	must(err, method+" "+url)
	defer response.Body.Close()
	if response.ProtoMajor != 2 {
		fail("%s %s answered over %s", method, url, response.Proto)
	}
	data, err := io.ReadAll(response.Body)
	must(err, "body of "+url)
	return response.StatusCode, data, response.Header
}

func viaGo(port string, ca string) {
	protocols := new(http.Protocols)
	transport := &http.Transport{Protocols: protocols, MaxConnsPerHost: 1}
	base := "http://127.0.0.1:" + port
	if ca == "" {
		protocols.SetUnencryptedHTTP2(true)
	} else {
		protocols.SetHTTP2(true)
		pem, err := os.ReadFile(ca)
		must(err, "CA")
		pool := x509.NewCertPool()
		pool.AppendCertsFromPEM(pem)
		transport.TLSClientConfig = &tls.Config{RootCAs: pool}
		base = "https://localhost:" + port
	}
	client := &http.Client{Transport: transport, Timeout: 30 * time.Second}

	status, body, header := fetch(client, "GET", base+"/hello", nil, nil)
	if status != 200 || string(body) != "hello over h2\n" || header.Get("X-Neo") != "yes" || header.Get("Content-Type") != "text/plain" {
		fail("GET /hello: %d %q %v", status, body, header)
	}
	fmt.Println("ok GET with header fields")

	var group sync.WaitGroup
	problems := make(chan string, 64)
	for i := 0; i < 60; i++ {
		group.Add(1)
		go func(i int) {
			defer group.Done()
			status, body, _ := fetch(client, "GET", fmt.Sprintf("%s/field?i=%d", base, i), nil, map[string]string{"X-Ask": fmt.Sprintf("ask-%d", i)})
			scheme, authority := "http", "127.0.0.1:"+port
			if ca != "" {
				scheme, authority = "https", "localhost:"+port
			}
			want := fmt.Sprintf("GET %s %s i=%d ask-%d", scheme, authority, i, i)
			if status != 200 || string(body) != want {
				problems <- fmt.Sprintf("%d %q, wanted %q", status, body, want)
			}
		}(i)
	}
	group.Wait()
	select {
	case problem := <-problems:
		fail("concurrent GET: %s", problem)
	default:
	}
	fmt.Println("ok 60 requests at once on one connection")

	upload := make([]byte, 700000)
	for i := range upload {
		upload[i] = byte(i*7 + i/251)
	}
	status, body, header = fetch(client, "POST", base+"/echo", upload, nil)
	if status != 200 || sha256.Sum256(body) != sha256.Sum256(upload) || header.Get("X-Bytes") != "700000" {
		fail("POST /echo: %d, %d bytes, %v", status, len(body), header)
	}
	fmt.Println("ok POST of 700000 bytes echoed")

	status, body, _ = fetch(client, "GET", base+"/big/5000000", nil, nil)
	if status != 200 || !bytes.Equal(body, pattern(5000000)) {
		fail("GET /big: %d, %d bytes", status, len(body))
	}
	fmt.Println("ok GET of 5000000 bytes")

	status, body, header = fetch(client, "HEAD", base+"/hello", nil, nil)
	if status != 200 || len(body) != 0 || header.Get("Content-Length") != "14" {
		fail("HEAD: %d %q %v", status, body, header)
	}
	status, body, _ = fetch(client, "GET", base+"/empty", nil, nil)
	if status != 204 || len(body) != 0 {
		fail("204: %d %q", status, body)
	}
	status, _, _ = fetch(client, "GET", base+"/nowhere", nil, nil)
	if status != 404 {
		fail("404: %d", status)
	}
	fmt.Println("ok HEAD, 204 and 404")

	status, _, _ = fetch(client, "POST", base+"/echo", make([]byte, 2<<20), nil)
	if status != 413 {
		fail("oversized POST: %d", status)
	}
	fmt.Println("ok a body over the limit is answered 413")

	held := make(chan string, 8)
	for i := 0; i < 5; i++ {
		go func(i int) {
			_, body, _ := fetch(client, "GET", fmt.Sprintf("%s/hold?%d", base, i), nil, nil)
			held <- string(body)
		}(i)
	}
	time.Sleep(300 * time.Millisecond)
	select {
	case early := <-held:
		fail("a held request was answered early: %q", early)
	default:
	}
	_, body, _ = fetch(client, "GET", base+"/release", nil, nil)
	seen := map[string]bool{}
	for i := 0; i < 5; i++ {
		seen[<-held] = true
	}
	if string(body) != "released" || len(seen) != 5 || !seen["held 0"] || !seen["held 4"] {
		fail("held requests: %q %v", body, seen)
	}
	fmt.Println("ok responses in another order than their requests")

	status, body, header = fetch(client, "POST", base+"/web/a%20b?x=1", []byte("abc"), map[string]string{"Cookie": "session=s1", "X-Ask": "bridge"})
	want := `{"method":"POST","path":"/web/a%20b","x":"1","session":"s1","agent":"bridge","body":3}`
	if status != 200 || string(body) != want || !strings.HasPrefix(header.Get("Content-Type"), "application/json") || header.Get("X-Content-Type-Options") != "nosniff" {
		fail("web bridge: %d %q %v", status, body, header)
	}
	fmt.Println("ok a WebRequest handler answered through the bridge")
	transport.CloseIdleConnections()
}

// ---- Frames by hand ---------------------------------------------------------

const preface = "PRI * HTTP/2.0\r\n\r\nSM\r\n\r\n"

type frame struct {
	kind, flags byte
	stream      uint32
	payload     []byte
}

type wire struct {
	conn    net.Conn
	credits int // WINDOW_UPDATE frames the server sent for streams
}

func (w *wire) send(kind, flags byte, stream uint32, payload []byte) {
	head := make([]byte, 9)
	head[0], head[1], head[2] = byte(len(payload)>>16), byte(len(payload)>>8), byte(len(payload))
	head[3], head[4] = kind, flags
	binary.BigEndian.PutUint32(head[5:], stream)
	_, err := w.conn.Write(append(head, payload...))
	must(err, "write")
}

// The next frame, or nil when none comes within the wait or the server closed.
func (w *wire) next(wait time.Duration) (*frame, bool) {
	w.conn.SetReadDeadline(time.Now().Add(wait))
	head := make([]byte, 9)
	if _, err := io.ReadFull(w.conn, head); err != nil {
		var timeout net.Error
		return nil, !(errors.As(err, &timeout) && timeout.Timeout())
	}
	payload := make([]byte, int(head[0])<<16|int(head[1])<<8|int(head[2]))
	_, err := io.ReadFull(w.conn, payload)
	must(err, "frame payload")
	return &frame{head[3], head[4], binary.BigEndian.Uint32(head[5:]) & 0x7fffffff, payload}, false
}

// The next frame that is not connection housekeeping.
func (w *wire) await(what string) *frame {
	for {
		f, closed := w.next(5 * time.Second)
		if f == nil {
			fail("%s: no frame (closed=%v)", what, closed)
		}
		if f.kind == 8 && f.stream != 0 {
			w.credits++
		}
		if f.kind == 4 || f.kind == 8 {
			continue
		}
		return f
	}
}

func literal(name, value string) []byte {
	return append(append([]byte{0, byte(len(name))}, name...), append([]byte{byte(len(value))}, value...)...)
}

func block(method, path string, more ...string) []byte {
	out := append(append(append(literal(":method", method), literal(":scheme", "http")...), literal(":path", path)...), literal(":authority", "raw.test")...)
	for i := 0; i+1 < len(more); i += 2 {
		out = append(out, literal(more[i], more[i+1])...)
	}
	return out
}

func open(port string, settings []byte) *wire {
	conn, err := net.Dial("tcp", "127.0.0.1:"+port)
	must(err, "connect")
	w := &wire{conn: conn}
	_, err = conn.Write([]byte(preface))
	must(err, "preface")
	w.send(4, 0, 0, settings)
	return w
}

// A whole response: its HEADERS, then DATA to END_STREAM.
func (w *wire) response(what string, stream uint32, first byte) []byte {
	f := w.await(what)
	if f.kind != 1 || f.stream != stream || f.flags&4 == 0 || len(f.payload) == 0 || f.payload[0] != first {
		fail("%s: wanted HEADERS on %d starting %#x, got kind %d on %d flags %#x %x", what, stream, first, f.kind, f.stream, f.flags, f.payload)
	}
	var body []byte
	for f.flags&1 == 0 {
		f = w.await(what)
		if f.kind != 0 || f.stream != stream {
			fail("%s: wanted DATA on %d, got kind %d on %d", what, stream, f.kind, f.stream)
		}
		body = append(body, f.payload...)
	}
	return body
}

func (w *wire) goaway(what string, code uint32) {
	f := w.await(what)
	if f.kind != 7 || len(f.payload) < 8 || binary.BigEndian.Uint32(f.payload[4:]) != code {
		fail("%s: wanted GOAWAY %d, got kind %d %x", what, code, f.kind, f.payload)
	}
	if f, closed := w.next(5 * time.Second); f != nil || !closed {
		fail("%s: the connection stayed open after GOAWAY", what)
	}
}

func (w *wire) reset(what string, stream, code uint32) {
	f := w.await(what)
	if f.kind != 3 || f.stream != stream || binary.BigEndian.Uint32(f.payload) != code {
		fail("%s: wanted RST_STREAM %d on %d, got kind %d on %d %x", what, code, stream, f.kind, f.stream, f.payload)
	}
}

func u32(value uint32) []byte { return binary.BigEndian.AppendUint32(nil, value) }

func raw(port, which string) {
	switch which {
	case "frames":
		w := open(port, nil)
		sawSettings, sawAck := false, false
		for !sawSettings || !sawAck {
			f, _ := w.next(5 * time.Second)
			if f == nil {
				fail("no SETTINGS from the server")
			}
			if f.kind == 4 && f.flags&1 == 0 {
				sawSettings = true
				w.send(4, 1, 0, nil)
			}
			if f.kind == 4 && f.flags&1 != 0 {
				sawAck = true
			}
		}
		w.send(6, 0, 0, []byte("12345678"))
		if f := w.await("PING"); f.kind != 6 || f.flags&1 == 0 || string(f.payload) != "12345678" {
			fail("PING was not acknowledged: kind %d %q", f.kind, f.payload)
		}
		fmt.Println("ok SETTINGS exchanged and PING answered")

		// HEADERS with padding and a priority field, continued twice.
		fields := block("GET", "/hello")
		first := append([]byte{3, 0, 0, 0, 0, 15}, fields[:10]...)
		w.send(1, 1|8|32, 1, append(first, 0, 0, 0))
		w.send(9, 0, 1, fields[10:20])
		w.send(9, 4, 1, fields[20:])
		if body := w.response("continued HEADERS", 1, 0x88); string(body) != "hello over h2\n" {
			fail("continued HEADERS: %q", body)
		}
		fmt.Println("ok padded HEADERS with a priority field, continued in two frames")

		w.send(1, 5, 3, block("GET", "/hello", "X-Upper", "no"))
		w.reset("uppercase field name", 3, 1)
		w.send(1, 5, 5, append(literal(":method", "GET"), literal(":path", "/hello")...))
		w.reset("missing :scheme", 5, 1)
		w.send(1, 5, 7, block("GET", "/hello", "connection", "close"))
		w.reset("connection-specific field", 7, 1)
		w.send(1, 4, 9, block("POST", "/echo", "content-length", "5"))
		w.send(0, 1, 9, []byte("abc"))
		w.reset("body shorter than content-length", 9, 1)
		w.send(1, 5, 11, block("CONNECT", "/hello"))
		w.reset("CONNECT", 11, 1)
		fmt.Println("ok malformed requests end their stream only")

		w.send(1, 4, 13, block("POST", "/echo"))
		w.send(0, 8, 13, append(append([]byte{4}, "pad"...), 0, 0, 0, 0))
		w.send(0, 0, 13, nil)
		w.send(1, 5, 13, literal("x-trailer", "dropped"))
		if body := w.response("padded DATA and trailers", 13, 0x88); string(body) != "pad" {
			fail("padded DATA and trailers: %q", body)
		}
		fmt.Println("ok padded DATA, an empty DATA frame and trailers")

		w.send(1, 5, 15, block("GET", "/hold?x"))
		w.send(1, 5, 17, block("GET", "/hello"))
		w.response("request after a held one", 17, 0x88)
		w.send(3, 0, 15, u32(8))
		w.send(0, 1, 15, []byte("late"))
		w.send(1, 5, 19, block("GET", "/release"))
		if body := w.response("release", 19, 0x88); string(body) != "released" {
			fail("release after a cancelled stream: %q", body)
		}
		fmt.Println("ok a stream cancelled by the client gets no response")
		w.send(7, 0, 0, append(u32(0), u32(0)...))
		w.conn.(*net.TCPConn).CloseWrite()
		if f, closed := w.next(5 * time.Second); f != nil || !closed {
			fail("the server did not close after GOAWAY")
		}
		fmt.Println("ok GOAWAY from the client ends the connection in order")
	case "windows":
		// A stream window of 1000 bytes, frames of 16384.
		w := open(port, append([]byte{0, 4}, u32(1000)...))
		w.send(1, 5, 1, block("GET", "/big/5000"))
		f := w.await("first window")
		if f.kind != 1 {
			fail("wanted HEADERS, got %d", f.kind)
		}
		var body []byte
		for len(body) < 1000 {
			f = w.await("first window")
			if f.kind != 0 || f.flags&1 != 0 {
				fail("first window: kind %d flags %#x", f.kind, f.flags)
			}
			body = append(body, f.payload...)
		}
		if f, _ := w.next(300 * time.Millisecond); f != nil || len(body) != 1000 {
			fail("the server sent past the stream window: %d bytes", len(body))
		}
		w.send(8, 0, 1, u32(2500))
		for len(body) < 3500 {
			body = append(body, w.await("second window").payload...)
		}
		if f, _ := w.next(300 * time.Millisecond); f != nil {
			fail("the server sent past the second window")
		}
		w.send(8, 0, 1, u32(100000))
		for f.flags&1 == 0 || f.kind != 0 {
			f = w.await("rest")
			body = append(body, f.payload...)
		}
		if !bytes.Equal(body, pattern(5000)) {
			fail("body across stream windows: %d bytes", len(body))
		}
		fmt.Println("ok a response waits for stream credit")

		// The stream window raised by SETTINGS; the connection window (65535,
		// 5000 used) now holds the responses back. The second request arrives
		// while the first waits, so both wait when credit comes.
		w.send(4, 0, 0, append([]byte{0, 4}, u32(1<<20)...))
		w.send(1, 5, 3, block("GET", "/big/200000"))
		got := map[uint32][]byte{}
		total := 0
		for total < 60535 {
			f = w.await("connection window")
			if f.kind == 0 {
				got[f.stream] = append(got[f.stream], f.payload...)
				total += len(f.payload)
			}
		}
		w.send(1, 5, 5, block("GET", "/big/200000"))
		if f, _ := w.next(300 * time.Millisecond); f == nil || f.kind != 1 || f.stream != 5 {
			fail("wanted the HEADERS of stream 5 while the connection window is empty")
		}
		if f, _ := w.next(300 * time.Millisecond); f != nil || total != 60535 {
			fail("the server sent past the connection window: %d bytes", total)
		}
		w.send(8, 0, 0, u32(100000))
		for total < 160535 {
			f = w.await("shared credit")
			if f.kind == 0 {
				got[f.stream] = append(got[f.stream], f.payload...)
				total += len(f.payload)
			}
		}
		if f, _ := w.next(300 * time.Millisecond); f != nil || len(got[5]) < 40000 || len(got[3]) < 60535+40000 {
			fail("shared credit: %d bytes, %d and %d", total, len(got[3]), len(got[5]))
		}
		w.send(8, 0, 0, u32(1<<20))
		for ended := 0; ended < 2; {
			f = w.await("rest of both")
			if f.kind == 0 {
				got[f.stream] = append(got[f.stream], f.payload...)
				if f.flags&1 != 0 {
					ended++
				}
			}
		}
		if !bytes.Equal(got[3], pattern(200000)) || !bytes.Equal(got[5], pattern(200000)) {
			fail("bodies across the connection window: %d and %d", len(got[3]), len(got[5]))
		}
		fmt.Println("ok two responses share the connection window, a frame each in turn")

		// An upload larger than the 1 MiB stream window: the server must return credit.
		w.send(1, 4, 7, block("POST", "/echo"))
		sent := 0
		chunk := pattern(16384)
		for sent < 900000 {
			w.send(0, 0, 7, chunk)
			sent += len(chunk)
		}
		w.send(0, 1, 7, nil)
		w.send(8, 0, 0, u32(1<<20))
		echoed := w.response("upload", 7, 0x88)
		if len(echoed) != sent || w.credits == 0 {
			fail("upload echoed %d of %d bytes, stream credit returned %d times", len(echoed), sent, w.credits)
		}
		fmt.Println("ok an upload of 901120 bytes in 16 KiB frames, its credit returned")
		w.conn.Close()
	case "preface":
		conn, err := net.Dial("tcp", "127.0.0.1:"+port)
		must(err, "connect")
		w := &wire{conn: conn}
		conn.Write([]byte("GET / HTTP/1.1\r\nHost: raw.test\r\n\r\n"))
		w.goaway("an HTTP/1.1 request", 1)
		fmt.Println("ok a connection without the preface ends with GOAWAY")
	case "oversized":
		w := open(port, nil)
		w.conn.Write([]byte{0, 0x4e, 0x20, 0, 0, 0, 0, 0, 1})
		w.goaway("a frame of 20000 bytes", 6)
		fmt.Println("ok a frame over the frame size ends the connection (FRAME_SIZE_ERROR)")
	case "zero":
		w := open(port, nil)
		w.send(8, 0, 0, u32(0))
		w.goaway("WINDOW_UPDATE of zero", 1)
		fmt.Println("ok a WINDOW_UPDATE of zero ends the connection")
	case "even":
		w := open(port, nil)
		w.send(1, 5, 2, block("GET", "/hello"))
		w.goaway("HEADERS on stream 2", 1)
		fmt.Println("ok HEADERS on a server stream id end the connection")
	case "backwards":
		w := open(port, nil)
		w.send(1, 5, 5, block("GET", "/hello"))
		w.response("stream 5", 5, 0x88)
		w.send(1, 5, 3, block("GET", "/hello"))
		w.goaway("HEADERS on a lower stream id", 5)
		fmt.Println("ok a stream id that goes backwards ends the connection (STREAM_CLOSED)")
	case "interleaved":
		w := open(port, nil)
		fields := block("GET", "/hello")
		w.send(1, 1, 1, fields[:10])
		w.send(6, 0, 0, []byte("12345678"))
		w.goaway("PING inside a header block", 1)
		fmt.Println("ok a frame inside a header block ends the connection")
	case "hpack":
		w := open(port, nil)
		w.send(1, 5, 1, []byte{0xff, 0xff, 0xff, 0xff, 0xff, 0xff})
		w.goaway("an undecodable header block", 9)
		fmt.Println("ok an undecodable header block ends the connection (COMPRESSION_ERROR)")
	case "names":
		w := open(port, nil)
		for i, fields := range [][]byte{block("GET", "/hello", "x: y", "1"), block("GET", "/hello", "x-a", "1\r\nx-b: 2"), block("GET", "/hello HTTP/1.1\r\nx: y")} {
			w.send(1, 5, uint32(2*i+1), fields)
			w.reset("a field that would add a line", uint32(2*i+1), 1)
		}
		w.send(1, 5, 7, block("GET", "/hello"))
		w.response("a sound request after them", 7, 0x88)
		fmt.Println("ok names, values and paths that would add a line end their stream")
		w.conn.Close()
	case "flood":
		w := open(port, nil)
		w.send(1, 1, 1, block("GET", "/hello"))
		for i := 0; i < 65; i++ {
			w.send(9, 0, 1, nil)
		}
		w.goaway("65 empty CONTINUATION frames", 11)
		fmt.Println("ok a header block in endless pieces ends the connection (ENHANCE_YOUR_CALM)")
	case "many":
		w := open(port, nil)
		for i := 0; i < 101; i++ {
			w.send(1, 5, uint32(2*i+1), block("GET", fmt.Sprintf("/hold?%d", i)))
		}
		w.reset("the 101st stream", 201, 7)
		w.send(1, 5, 203, block("GET", "/hello"))
		w.reset("another while 100 are open", 203, 7)
		w.send(3, 0, 1, u32(8))
		w.send(1, 5, 205, block("GET", "/release"))
		done := map[uint32]bool{}
		for len(done) < 100 {
			f := w.await("released streams")
			if f.kind == 0 && f.flags&1 != 0 {
				done[f.stream] = true
			}
		}
		if done[1] || !done[3] || !done[199] || !done[205] {
			fail("released streams: %d", len(done))
		}
		fmt.Println("ok 100 streams at once, further ones refused (REFUSED_STREAM)")
		w.conn.Close()
	default:
		fail("unknown case %s", which)
	}
}

func main() {
	if len(os.Args) >= 3 && os.Args[1] == "go" {
		ca := ""
		if len(os.Args) > 3 {
			ca = os.Args[3]
		}
		viaGo(os.Args[2], ca)
		return
	}
	if len(os.Args) == 4 && os.Args[1] == "raw" {
		raw(os.Args[2], os.Args[3])
		return
	}
	fail("usage: %s", strings.Join(os.Args, " "))
}
