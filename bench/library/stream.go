// The same measurements as stream.neo with Go's compress/flate.
package main

import (
	"bytes"
	"compress/flate"
	"fmt"
	"io"
	"os"
	"time"
)

type counter struct{ n int64 }

func (c *counter) Write(p []byte) (int, error) { c.n += int64(len(p)); return len(p), nil }

func unpack(packed []byte) int64 {
	r := flate.NewReader(bytes.NewReader(packed))
	buf := make([]byte, 32768)
	var size int64
	for {
		n, err := r.Read(buf)
		size += int64(n)
		if err == io.EOF {
			return size
		}
		if err != nil {
			panic(err)
		}
	}
}

func pack(data []byte) int64 {
	c := &counter{}
	w, _ := flate.NewWriter(c, 6)
	for at := 0; at < len(data); at += 65536 {
		end := at + 65536
		if end > len(data) {
			end = len(data)
		}
		w.Write(data[at:end])
		w.Flush()
	}
	w.Close()
	return c.n
}

func main() {
	data, err := os.ReadFile(os.Args[1])
	if err != nil {
		panic(err)
	}
	var packed bytes.Buffer
	w, _ := flate.NewWriter(&packed, 6)
	w.Write(data)
	w.Close()
	best := time.Duration(-1)
	var size int64
	for i := 0; i < 5; i++ {
		start := time.Now()
		size = unpack(packed.Bytes())
		if took := time.Since(start); best < 0 || took < best {
			best = took
		}
	}
	fmt.Printf("inflate-stream %d %.1f\n", size, float64(best.Nanoseconds())/1e6)
	best = -1
	for i := 0; i < 5; i++ {
		start := time.Now()
		size = pack(data)
		if took := time.Since(start); best < 0 || took < best {
			best = took
		}
	}
	fmt.Printf("deflate-stream %d %.1f\n", size, float64(best.Nanoseconds())/1e6)
}
