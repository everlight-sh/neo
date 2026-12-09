// TLS 1.3 server for bench/tls on crypto/tls: server CHAIN.pem KEY.pem PORT.
// The same program as server.neo: one connection at a time on 127.0.0.1; after
// the handshake the client closes, or sends two little-endian counts, the bytes
// to read and the bytes to write back in 16 KiB records. No session tickets, as
// the Neo server issues none.
package main

import (
	"crypto/tls"
	"encoding/binary"
	"fmt"
	"io"
	"net"
	"os"
)

func main() {
	certificate, err := tls.LoadX509KeyPair(os.Args[1], os.Args[2])
	if err != nil {
		panic(err)
	}
	config := &tls.Config{Certificates: []tls.Certificate{certificate}, MinVersion: tls.VersionTLS13, SessionTicketsDisabled: true}
	listener, err := net.Listen("tcp", "127.0.0.1:"+os.Args[3])
	if err != nil {
		panic(err)
	}
	fmt.Println("ready")
	block := make([]byte, 16384)
	for i := range block {
		block[i] = byte(i % 251)
	}
	scratch := make([]byte, 16640)
	for {
		plain, err := listener.Accept()
		if err != nil {
			panic(err)
		}
		conn := tls.Server(plain, config)
		if err := conn.Handshake(); err != nil {
			fmt.Fprintln(os.Stderr, "handshake:", err)
			conn.Close()
			continue
		}
		if _, err := io.ReadFull(conn, scratch[:16]); err != nil {
			conn.Close()
			continue
		}
		up := int64(binary.LittleEndian.Uint64(scratch[0:8]))
		down := int64(binary.LittleEndian.Uint64(scratch[8:16]))
		for up > 0 {
			n, err := conn.Read(scratch)
			if err != nil {
				fmt.Fprintln(os.Stderr, "transfer failed")
				break
			}
			up -= int64(n)
		}
		for down > 0 {
			size := int64(len(block))
			if down < size {
				size = down
			}
			if _, err := conn.Write(block[:size]); err != nil {
				fmt.Fprintln(os.Stderr, "transfer failed")
				break
			}
			down -= size
		}
		conn.Close()
	}
}
