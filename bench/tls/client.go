// Load for bench/tls, the same against either server:
//
//	client -ca CA.pem -port P -mode handshake -seconds S
//	  full TLS 1.3 handshakes, one connection at a time: connect, handshake
//	  (certificate chain and CertificateVerify checked), close. No resumption.
//	client -ca CA.pem -port P -mode bulk -mib N
//	  N MiB to the server in 16 KiB records, timed until the server has read
//	  them all (it answers with one byte); then N MiB from the server.
//
// The suite is the one both servers choose for this client,
// TLS_AES_128_GCM_SHA256 on a CPU with AES instructions; the client prints it.
package main

import (
	"crypto/tls"
	"crypto/x509"
	"encoding/binary"
	"flag"
	"fmt"
	"io"
	"net"
	"os"
	"time"
)

var (
	caFile  = flag.String("ca", "", "PEM trust anchor")
	port    = flag.Int("port", 0, "server port on 127.0.0.1")
	mode    = flag.String("mode", "handshake", "handshake or bulk")
	seconds = flag.Float64("seconds", 5, "handshake mode: how long")
	mib     = flag.Int64("mib", 256, "bulk mode: MiB each way")
)

func connect(config *tls.Config) *tls.Conn {
	plain, err := net.Dial("tcp", fmt.Sprintf("127.0.0.1:%d", *port))
	if err != nil {
		panic(err)
	}
	conn := tls.Client(plain, config)
	if err := conn.Handshake(); err != nil {
		panic(err)
	}
	return conn
}

func main() {
	flag.Parse()
	pem, err := os.ReadFile(*caFile)
	if err != nil {
		panic(err)
	}
	pool := x509.NewCertPool()
	pool.AppendCertsFromPEM(pem)
	config := &tls.Config{RootCAs: pool, ServerName: "localhost", MinVersion: tls.VersionTLS13}
	if *mode == "handshake" {
		// A few first, so that neither side is timed starting up.
		for i := 0; i < 20; i++ {
			connect(config).Close()
		}
		start := time.Now()
		count := 0
		suite := uint16(0)
		for time.Since(start).Seconds() < *seconds {
			conn := connect(config)
			suite = conn.ConnectionState().CipherSuite
			conn.Close()
			count++
		}
		elapsed := time.Since(start).Seconds()
		fmt.Printf("handshakes %d seconds %.3f per_second %.1f suite %s\n", count, elapsed, float64(count)/elapsed, tls.CipherSuiteName(suite))
		return
	}
	total := *mib << 20
	block := make([]byte, 16384)
	header := make([]byte, 16)
	// Up: the server reads `total` bytes and answers with one.
	conn := connect(config)
	binary.LittleEndian.PutUint64(header[0:], uint64(total))
	binary.LittleEndian.PutUint64(header[8:], 1)
	conn.Write(header)
	start := time.Now()
	for sent := int64(0); sent < total; sent += int64(len(block)) {
		if _, err := conn.Write(block); err != nil {
			panic(err)
		}
	}
	if _, err := io.ReadFull(conn, header[:1]); err != nil {
		panic(err)
	}
	up := time.Since(start).Seconds()
	conn.Close()
	// Down: the server writes `total` bytes.
	conn = connect(config)
	binary.LittleEndian.PutUint64(header[0:], 0)
	binary.LittleEndian.PutUint64(header[8:], uint64(total))
	conn.Write(header)
	start = time.Now()
	scratch := make([]byte, 65536)
	for got := int64(0); got < total; {
		n, err := conn.Read(scratch)
		if err != nil {
			panic(err)
		}
		got += int64(n)
	}
	down := time.Since(start).Seconds()
	suite := conn.ConnectionState().CipherSuite
	conn.Close()
	fmt.Printf("mib %d up_seconds %.3f up_mib_per_second %.1f down_seconds %.3f down_mib_per_second %.1f suite %s\n",
		*mib, up, float64(*mib)/up, down, float64(*mib)/down, tls.CipherSuiteName(suite))
}
