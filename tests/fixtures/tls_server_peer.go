// Clients for tests/drivers/tls_server_language.neo, standard library only.
//
//	-mode client: crypto/tls. Prints "hrr true|false", "suite NAME", "alpn NAME",
//	  "reply TEXT" or "error ...".
//	-mode raw: a TLS 1.3 client written out by hand (X25519, TLS_AES_128_GCM_SHA256),
//	  so that -case can send what no real client sends. Prints "hrr", "finished ok"
//	  (the server's Finished verified against this client's transcript),
//	  "certificate verify ok", "keyupdate answered", "reply TEXT", "alert N" for an
//	  alert from the server (plaintext or protected), "closed", or "error ...".
package main

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"crypto/ecdh"
	"crypto/ecdsa"
	"crypto/hkdf"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/binary"
	"flag"
	"fmt"
	"io"
	"net"
	"os"
	"strings"
	"time"
)

var (
	mode       = flag.String("mode", "client", "client or raw")
	port       = flag.Int("port", 0, "server port on 127.0.0.1")
	caFile     = flag.String("ca", "", "PEM trust anchor")
	serverName = flag.String("servername", "localhost", "SNI and certificate name")
	alpn       = flag.String("alpn", "", "comma-separated ALPN offer")
	curves     = flag.String("curves", "", "comma-separated key-exchange preference: x25519, p256")
	kind       = flag.String("case", "ok", "raw mode: what to send")
	bulk       = flag.Int("bulk", 0, "client mode: bytes to send and expect back")
	certFile   = flag.String("cert", "", "client mode: PEM client certificate chain")
	keyFile    = flag.String("key", "", "client mode: its PEM key")
	resume     = flag.Int("resume", 0, "client mode: connections to make, each resuming the one before")
)

func fail(format string, args ...any) {
	fmt.Printf("error "+format+"\n", args...)
	os.Exit(0)
}

// A connection that remembers the first bytes the server sent.
type recorded struct {
	net.Conn
	first []byte
}

func (r *recorded) Read(p []byte) (int, error) {
	n, err := r.Conn.Read(p)
	if len(r.first) < 64 {
		r.first = append(r.first, p[:n]...)
	}
	return n, err
}

var retryRandom = []byte{0xcf, 0x21, 0xad, 0x74, 0xe5, 0x9a, 0x61, 0x11, 0xbe, 0x1d, 0x8c, 0x02, 0x1e, 0x65, 0xb8, 0x91,
	0xc2, 0xa2, 0x11, 0x16, 0x7a, 0xbb, 0x8c, 0x5e, 0x07, 0x9e, 0x09, 0xe2, 0xc8, 0xa8, 0x33, 0x9c}

func client() {
	pem, err := os.ReadFile(*caFile)
	if err != nil {
		fail("%v", err)
	}
	pool := x509.NewCertPool()
	pool.AppendCertsFromPEM(pem)
	config := &tls.Config{RootCAs: pool, ServerName: *serverName, MinVersion: tls.VersionTLS13}
	if *alpn != "" {
		config.NextProtos = strings.Split(*alpn, ",")
	}
	for _, name := range strings.Split(*curves, ",") {
		switch name {
		case "x25519":
			config.CurvePreferences = append(config.CurvePreferences, tls.X25519)
		case "p256":
			config.CurvePreferences = append(config.CurvePreferences, tls.CurveP256)
		}
	}
	if *certFile != "" {
		pair, err := tls.LoadX509KeyPair(*certFile, *keyFile)
		if err != nil {
			fail("%v", err)
		}
		config.Certificates = []tls.Certificate{pair}
	}
	if *resume > 0 {
		// One connection after another, each offering the ticket of the one before.
		config.ClientSessionCache = tls.NewLRUClientSessionCache(4)
		for i := 0; i < *resume; i++ {
			connect(config, true)
		}
		return
	}
	connect(config, false)
}

func connect(config *tls.Config, resuming bool) {
	plain, err := net.DialTimeout("tcp", fmt.Sprintf("127.0.0.1:%d", *port), 5*time.Second)
	if err != nil {
		fail("%v", err)
	}
	wire := &recorded{Conn: plain}
	conn := tls.Client(wire, config)
	conn.SetDeadline(time.Now().Add(5 * time.Second))
	if err := conn.Handshake(); err != nil {
		fail("%v", err)
	}
	state := conn.ConnectionState()
	fmt.Printf("hrr %v\n", len(wire.first) >= 43 && bytes.Equal(wire.first[11:43], retryRandom))
	if resuming {
		fmt.Printf("resumed %v\n", state.DidResume)
	}
	fmt.Printf("suite %s\nalpn %s\n", tls.CipherSuiteName(state.CipherSuite), state.NegotiatedProtocol)
	if *bulk > 0 {
		// Against the fixture's mirror mode: random bytes out in one write (many
		// records), the same bytes back.
		message := make([]byte, *bulk)
		rand.Read(message)
		go conn.Write(message)
		got := make([]byte, len(message))
		if _, err := io.ReadFull(conn, got); err != nil {
			fail("%v", err)
		}
		if !bytes.Equal(got, message) {
			fail("mirrored bytes differ")
		}
		fmt.Printf("mirrored %d bytes\n", len(got))
	} else {
		conn.Write([]byte("Go TLS\n"))
		got := make([]byte, 12)
		if _, err := io.ReadFull(conn, got); err != nil {
			fail("%v", err)
		}
		fmt.Printf("reply %s", got)
	}
	conn.Close()
}

// ---- the raw client ----

func u16(v int) []byte { return []byte{byte(v >> 8), byte(v)} }
func u24(v int) []byte { return []byte{byte(v >> 16), byte(v >> 8), byte(v)} }
func cat(parts ...[]byte) []byte {
	return bytes.Join(parts, nil)
}
func extension(kind int, body []byte) []byte  { return cat(u16(kind), u16(len(body)), body) }
func handshake(kind byte, body []byte) []byte { return cat([]byte{kind}, u24(len(body)), body) }
func record(kind byte, body []byte) []byte {
	return cat([]byte{kind, 3, 3}, u16(len(body)), body)
}

func label(secret []byte, name string, context []byte, size int) []byte {
	info := cat(u16(size), []byte{byte(len(name) + 6)}, []byte("tls13 "+name), []byte{byte(len(context))}, context)
	out, err := hkdf.Expand(sha256.New, secret, string(info), size)
	if err != nil {
		panic(err)
	}
	return out
}

type keys struct {
	aead cipher.AEAD
	iv   []byte
	seq  uint64
}

func newKeys(secret []byte) *keys {
	block, _ := aes.NewCipher(label(secret, "key", nil, 16))
	aead, _ := cipher.NewGCM(block)
	return &keys{aead: aead, iv: label(secret, "iv", nil, 12)}
}
func (k *keys) nonce() []byte {
	nonce := append([]byte{}, k.iv...)
	for i := 0; i < 8; i++ {
		nonce[11-i] ^= byte(k.seq >> (8 * i))
	}
	k.seq++
	return nonce
}
func (k *keys) seal(kind byte, body []byte) []byte {
	header := cat([]byte{23, 3, 3}, u16(len(body)+17))
	return cat(header, k.aead.Seal(nil, k.nonce(), append(append([]byte{}, body...), kind), header))
}

type raw struct {
	conn       net.Conn
	read       *keys
	transcript []byte
	pending    []byte // decrypted handshake bytes not yet consumed
}

// One record: its type and body, decrypted when keys are installed. A
// plaintext or protected alert ends the run with "alert N".
func (r *raw) record() (byte, []byte) {
	header := make([]byte, 5)
	if _, err := io.ReadFull(r.conn, header); err != nil {
		fmt.Println("closed")
		os.Exit(0)
	}
	body := make([]byte, int(header[3])<<8|int(header[4]))
	if _, err := io.ReadFull(r.conn, body); err != nil {
		fail("truncated record")
	}
	kind := header[0]
	if kind == 23 && r.read != nil {
		plain, err := r.read.aead.Open(nil, r.read.nonce(), body, header)
		if err != nil {
			fail("record does not authenticate")
		}
		end := len(plain) - 1
		for end >= 0 && plain[end] == 0 {
			end--
		}
		kind, body = plain[end], plain[:end]
	}
	if kind == 21 && len(body) == 2 {
		if body[1] == 0 {
			fmt.Println("closed")
		} else {
			fmt.Printf("alert %d\n", body[1])
		}
		os.Exit(0)
	}
	return kind, body
}

// The next handshake message, skipping ChangeCipherSpec.
func (r *raw) message() []byte {
	for len(r.pending) < 4 || len(r.pending) < 4+int(r.pending[1])<<16+int(r.pending[2])<<8+int(r.pending[3]) {
		kind, body := r.record()
		if kind == 20 {
			continue
		}
		if kind != 22 {
			fail("record type %d in the handshake", kind)
		}
		r.pending = append(r.pending, body...)
	}
	size := 4 + int(r.pending[1])<<16 + int(r.pending[2])<<8 + int(r.pending[3])
	message := r.pending[:size]
	r.pending = r.pending[size:]
	return message
}

func digest(b []byte) []byte { h := sha256.Sum256(b); return h[:] }

func clientHello(random, sid, share []byte, variant string) []byte {
	suites := []byte{0x13, 0x01}
	methods := []byte{1, 0}
	versions := []byte{2, 3, 4}
	groups := []byte{0, 2, 0, 0x1d}
	schemes := []byte{0, 2, 4, 3}
	shares := cat(u16(0x1d), u16(len(share)), share)
	if share == nil {
		shares = nil
	}
	switch variant {
	case "nosuite":
		suites = []byte{0x13, 0x02}
	case "compression":
		methods = []byte{2, 1, 0}
	case "notls13":
		versions = []byte{2, 3, 3}
	case "nogroup":
		groups = []byte{0, 2, 0, 0x17}
		shares = cat(u16(0x17), u16(65), bytes.Repeat([]byte{4}, 65))
	case "noscheme":
		schemes = []byte{0, 2, 8, 4}
	}
	extensions := cat(extension(43, versions), extension(10, groups), extension(51, cat(u16(len(shares)), shares)))
	if variant != "nosigalgs" {
		extensions = cat(extensions, extension(13, schemes))
	}
	switch variant {
	case "duplicate":
		extensions = cat(extensions, extension(43, versions))
	case "duplicate-unknown":
		extensions = cat(extension(0x4a4a, nil), extensions, extension(0x4a4a, nil))
	case "alpn":
		extensions = cat(extensions, extension(16, []byte{0, 4, 3, 'f', 'o', 'o'}))
	case "name":
		extensions = cat(extensions, extension(0, cat(u16(8), []byte{0}, u16(5), []byte("a b.c"))))
	case "psk-first":
		identity := cat(u16(4), []byte("tick"), []byte{0, 0, 0, 0})
		binder := cat([]byte{32}, make([]byte, 32))
		extensions = cat(extension(45, []byte{1, 1}), extension(41, cat(u16(len(identity)), identity, u16(len(binder)), binder)), extensions)
	}
	body := cat([]byte{3, 3}, random, []byte{byte(len(sid))}, sid, u16(len(suites)), suites, methods, u16(len(extensions)), extensions)
	if variant == "trailing" {
		body = append(body, 0)
	}
	return handshake(1, body)
}

func rawClient() {
	conn, err := net.DialTimeout("tcp", fmt.Sprintf("127.0.0.1:%d", *port), 5*time.Second)
	if err != nil {
		fail("%v", err)
	}
	conn.SetDeadline(time.Now().Add(8 * time.Second))
	r := &raw{conn: conn}
	random, sid := make([]byte, 32), make([]byte, 32)
	rand.Read(random)
	rand.Read(sid)
	private, _ := ecdh.X25519().GenerateKey(rand.Reader)
	share := private.PublicKey().Bytes()
	retry := strings.HasPrefix(*kind, "hrr")
	first := share
	switch {
	case retry:
		first = nil
	case *kind == "badshare":
		first = share[:31]
	case *kind == "lowshare":
		first = make([]byte, 32)
	}
	hello := clientHello(random, sid, first, *kind)
	switch *kind {
	case "stall":
		conn.Write(record(22, hello)[:20])
		io.Copy(io.Discard, conn)
		fmt.Println("closed")
		return
	case "truncated":
		conn.Write(record(22, hello)[:60])
		conn.(*net.TCPConn).CloseWrite()
		io.Copy(io.Discard, conn)
		fmt.Println("closed")
		return
	case "oversized":
		// A ClientHello header announcing 20,000 bytes, and that many bytes after it.
		conn.Write(record(22, cat([]byte{1}, u24(20000), make([]byte, 16000))))
		conn.Write(record(22, make([]byte, 4000)))
	case "garbage":
		conn.Write([]byte("GET / HTTP/1.1\r\nHost: localhost\r\n\r\n"))
	case "ccs-first":
		conn.Write(cat(record(20, []byte{1}), record(22, hello)))
	case "not-hello":
		conn.Write(record(22, handshake(2, hello[4:])))
	case "fragment":
		// Three records, written a byte at a time.
		wire := cat(record(22, hello[:7]), record(22, hello[7:100]), record(22, hello[100:]))
		for i := range wire {
			conn.Write(wire[i : i+1])
		}
	default:
		conn.Write(record(22, hello))
	}
	r.transcript = hello
	server := r.message()
	if len(server) >= 38 && bytes.Equal(server[6:38], retryRandom) {
		fmt.Println("hrr")
		if !retry {
			fail("unexpected HelloRetryRequest")
		}
		second := share
		secondRandom := random
		switch *kind {
		case "hrr-noshare":
			second = nil
		case "hrr-changed":
			secondRandom = make([]byte, 32)
		}
		again := clientHello(secondRandom, sid, second, "")
		r.transcript = cat([]byte{254, 0, 0, 32}, digest(hello), server, again)
		conn.Write(cat(record(20, []byte{1}), record(22, again)))
		server = r.message()
	} else if retry {
		fail("no HelloRetryRequest")
	}
	if server[0] != 2 {
		fail("message type %d instead of ServerHello", server[0])
	}
	r.transcript = cat(r.transcript, server)
	// ServerHello: version, random, the echoed session id, suite 0x1301, then extensions.
	at := 39 + int(server[38])
	if !bytes.Equal(server[39:at], sid) || server[at] != 0x13 || server[at+1] != 0x01 {
		fail("ServerHello session id or suite")
	}
	var peer []byte
	for at += 5; at < len(server); at += 4 + int(binary.BigEndian.Uint16(server[at+2:])) {
		if binary.BigEndian.Uint16(server[at:]) == 51 {
			peer = server[at+8 : at+40]
		}
	}
	public, err := ecdh.X25519().NewPublicKey(peer)
	if err != nil {
		fail("server key share: %v", err)
	}
	shared, err := private.ECDH(public)
	if err != nil {
		fail("ECDH: %v", err)
	}
	zeros := make([]byte, 32)
	early, _ := hkdf.Extract(sha256.New, zeros, zeros)
	handshakeSecret, _ := hkdf.Extract(sha256.New, shared, label(early, "derived", digest(nil), 32))
	clientHS := label(handshakeSecret, "c hs traffic", digest(r.transcript), 32)
	serverHS := label(handshakeSecret, "s hs traffic", digest(r.transcript), 32)
	r.read = newKeys(serverHS)
	write := newKeys(clientHS)
	var leaf *x509.Certificate
	for {
		message := r.message()
		switch message[0] {
		case 11:
			size := int(message[8])<<16 | int(message[9])<<8 | int(message[10])
			leaf, err = x509.ParseCertificate(message[11 : 11+size])
			if err != nil {
				fail("certificate: %v", err)
			}
		case 15:
			signed := cat(bytes.Repeat([]byte{32}, 64), []byte("TLS 1.3, server CertificateVerify\x00"), digest(r.transcript))
			key, ok := leaf.PublicKey.(*ecdsa.PublicKey)
			if !ok || message[4] != 4 || message[5] != 3 || !ecdsa.VerifyASN1(key, digest(signed), message[8:]) {
				fail("CertificateVerify rejected")
			}
			fmt.Println("certificate verify ok")
		case 20:
			mac := hmac.New(sha256.New, label(serverHS, "finished", nil, 32))
			mac.Write(digest(r.transcript))
			if !hmac.Equal(mac.Sum(nil), message[4:]) {
				fail("server Finished rejected")
			}
			fmt.Println("finished ok")
		}
		r.transcript = cat(r.transcript, message)
		if message[0] == 20 {
			break
		}
	}
	master, _ := hkdf.Extract(sha256.New, zeros, label(handshakeSecret, "derived", digest(nil), 32))
	clientApp := label(master, "c ap traffic", digest(r.transcript), 32)
	serverApp := label(master, "s ap traffic", digest(r.transcript), 32)
	mac := hmac.New(sha256.New, label(clientHS, "finished", nil, 32))
	mac.Write(digest(r.transcript))
	verify := mac.Sum(nil)
	if *kind == "finished" {
		verify[7] ^= 1
	}
	var finished []byte
	if *kind == "no-finished" {
		// Application data where the Finished belongs.
		finished = write.seal(23, []byte("too early\n"))
	} else {
		finished = write.seal(22, handshake(20, verify))
	}
	if *kind == "tag" {
		finished[len(finished)-1] ^= 1
	}
	conn.Write(finished)
	// From its Finished on, the server writes with the application key.
	r.read = newKeys(serverApp)
	write = newKeys(clientApp)
	if *kind == "keyupdate" {
		// KeyUpdate(update_requested): the next records use the next client key,
		// and the server answers with a KeyUpdate of its own before the echo.
		conn.Write(write.seal(22, []byte{24, 0, 0, 1, 1}))
		write = newKeys(label(clientApp, "traffic upd", nil, 32))
	}
	conn.Write(write.seal(23, []byte("raw TLS\n")))
	for {
		kind, body := r.record()
		if kind == 22 && bytes.Equal(body, []byte{24, 0, 0, 1, 0}) {
			fmt.Println("keyupdate answered")
			r.read = newKeys(label(serverApp, "traffic upd", nil, 32))
			continue
		}
		if kind != 23 {
			fail("record type %d after the handshake", kind)
		}
		fmt.Printf("reply %s", body)
		break
	}
	conn.Write(write.seal(21, []byte{1, 0}))
	r.record() // the server's close_notify: "closed"
	fail("data after close")
}

func main() {
	flag.Parse()
	if *mode == "raw" {
		rawClient()
	} else {
		client()
	}
}
