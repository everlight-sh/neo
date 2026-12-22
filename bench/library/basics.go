// The same measurements as basics.neo with Go's standard library
// (golang.org/x is not used: chacha20-poly1305 and pbkdf2 rows are skipped
// when the toolchain has no public package for them).
package main

import (
	"bytes"
	"crypto/ecdh"
	"crypto/ecdsa"
	"crypto/ed25519"
	"crypto/elliptic"
	"crypto/hmac"
	"crypto/md5"
	"crypto/pbkdf2"
	"crypto/rand"
	"crypto/sha1"
	"crypto/sha256"
	"crypto/sha512"
	"encoding/base64"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"hash/crc32"
	"math/big"
	"net/url"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

func mixed(n int) []byte {
	out := make([]byte, n)
	x := int64(1)
	for i := range out {
		out[i] = byte(x / 65536 % 256)
		x = (x*1103515245 + 12345) % 2147483648
	}
	return out
}
func table(rows int) string {
	var b strings.Builder
	for i := 0; i < rows; i++ {
		fmt.Fprintf(&b, "%d,name %d,\"a \"\"quoted\"\" field, %d\",%d.5\n", i, i*7919%1000, i, i%97)
	}
	return b.String()
}
func prose(rows int) string {
	var b strings.Builder
	for i := 0; i < rows; i++ {
		fmt.Fprintf(&b, "café number %d costs 5 €, plain words follow it here; ", i)
	}
	return b.String()
}
func objects(rows int) []byte {
	var b strings.Builder
	b.WriteString("[")
	for i := 0; i < rows; i++ {
		if i > 0 {
			b.WriteString(",")
		}
		fmt.Fprintf(&b, "{\"id\":%d,\"name\":\"user %d\",\"score\":%d.25,\"tags\":[\"a\",\"b\"],\"ok\":true}", i, i, i%100)
	}
	b.WriteString("]")
	return []byte(b.String())
}
func first(b []byte) int64 { return int64(b[0]) + 256*int64(b[len(b)-1]) }

type item struct {
	ID    int      `json:"id"`
	Name  string   `json:"name"`
	Score float64  `json:"score"`
	Tags  []string `json:"tags"`
	OK    bool     `json:"ok"`
}

func timed(name string, work func() int64) {
	least := time.Duration(-1)
	var result int64
	for i := 0; i < 5; i++ {
		start := time.Now()
		result = work()
		if took := time.Since(start); least < 0 || took < least {
			least = took
		}
	}
	fmt.Printf("%s %d %.2f\n", name, result, float64(least.Nanoseconds())/1e6)
}
func times(n int, f func() int64) func() int64 {
	return func() int64 {
		total := int64(0)
		for i := 0; i < n; i++ {
			total += f()
		}
		return total
	}
}
func yes(ok bool) int64 {
	if ok {
		return 1
	}
	return 0
}

func main() {
	data := mixed(1048576)
	key := data[100:132]
	small := data[:64]
	encoded := base64.StdEncoding.EncodeToString(data)
	text := prose(16000)
	escaped := url.QueryEscape(prose(4000))
	rows := table(20000)
	doc := objects(10000)
	message := []byte("message")
	digest := sha256.Sum256(message)
	private := &ecdsa.PrivateKey{D: new(big.Int).SetBytes(key)}
	private.Curve = elliptic.P256()
	private.X, private.Y = private.Curve.ScalarBaseMult(key)
	signature, _ := ecdsa.SignASN1(rand.Reader, private, digest[:])
	edkey := ed25519.NewKeyFromSeed(key)
	edpublic := edkey.Public().(ed25519.PublicKey)
	edsignature := ed25519.Sign(edkey, message)

	timed("base64-encode", func() int64 { return int64(len(base64.StdEncoding.EncodeToString(data))) })
	timed("base64-decode", func() int64 { b, _ := base64.StdEncoding.DecodeString(encoded); return int64(len(b)) })
	timed("sha1", func() int64 { s := sha1.Sum(data); return first(s[:]) })
	timed("sha256", func() int64 { s := sha256.Sum256(data); return first(s[:]) })
	timed("sha512", func() int64 { s := sha512.Sum512(data); return first(s[:]) })
	timed("md5", func() int64 { s := md5.Sum(data); return first(s[:]) })
	timed("sha256-64", times(20000, func() int64 { s := sha256.Sum256(small); return first(s[:]) }))
	timed("hmac-sha256-64", times(20000, func() int64 { h := hmac.New(sha256.New, key); h.Write(small); return first(h.Sum(nil)) }))
	timed("pbkdf2", func() int64 { b, _ := pbkdf2.Key(sha256.New, "password", []byte("salt"), 10000, 32); return first(b) })
	timed("url-encode", func() int64 { return int64(len(url.QueryEscape(text))) })
	timed("url-decode", func() int64 { s, _ := url.QueryUnescape(escaped); return int64(len(s)) })
	timed("float-parse", func() int64 {
		total := int64(0)
		for i := int64(0); i < 200000; i++ {
			v, _ := strconv.ParseFloat(strconv.FormatInt(i%1000, 10)+"."+strconv.FormatInt(i*7919%1000003, 10), 64)
			total += int64(v)
		}
		return total
	})
	timed("float-text", func() int64 {
		total := int64(0)
		for i := int64(0); i < 200000; i++ {
			total += int64(len(strconv.FormatFloat(float64(i*7919%1000003)/1000, 'g', -1, 64)))
		}
		return total
	})
	timed("csv-parse", func() int64 {
		all, err := csv.NewReader(strings.NewReader(rows)).ReadAll()
		if err != nil {
			panic(err)
		}
		cells := 0
		for _, r := range all {
			cells += len(r)
		}
		return int64(len(all) + cells)
	})
	timed("utf8-valid", times(20, func() int64 { return yes(utf8.ValidString(text)) }))
	timed("rfc3339", func() int64 {
		total := int64(0)
		for i := int64(0); i < 100000; i++ {
			t, _ := time.Parse(time.RFC3339Nano, time.UnixMilli(1700000000000+i*1234567).UTC().Format("2006-01-02T15:04:05.000Z07:00"))
			total += t.UnixMilli() % 1000
		}
		return total
	})
	timed("crc32", func() int64 { return int64(crc32.ChecksumIEEE(data)) })
	timed("json-objects", func() int64 {
		var items []item
		if err := json.NewDecoder(bytes.NewReader(doc)).Decode(&items); err != nil {
			panic(err)
		}
		total := int64(0)
		for _, i := range items {
			total += int64(i.ID)
		}
		return total
	})
	timed("p256-verify", times(100, func() int64 { d := sha256.Sum256(message); return yes(ecdsa.VerifyASN1(&private.PublicKey, d[:], signature)) }))
	timed("p256-sign", times(100, func() int64 {
		d := sha256.Sum256(message)
		s, _ := ecdsa.SignASN1(rand.Reader, private, d[:])
		return yes(len(s) > 60)
	}))
	timed("ed25519-verify", times(100, func() int64 { return yes(ed25519.Verify(edpublic, message, edsignature)) }))
	timed("ed25519-sign", times(100, func() int64 { return first(ed25519.Sign(edkey, message)) }))
	timed("x25519", times(100, func() int64 { k, _ := ecdh.X25519().NewPrivateKey(key); return first(k.PublicKey().Bytes()) }))
	timed("hashmap", func() int64 {
		m := map[int64]int64{}
		for i := int64(0); i < 200000; i++ {
			m[i*7919%1000003] = i
		}
		total := int64(len(m))
		for i := int64(0); i < 200000; i++ {
			total += m[i*7919%1000003] % 7
		}
		return total
	})
	timed("int-text-parse", func() int64 {
		total := int64(0)
		for i := int64(0); i < 500000; i++ {
			v, _ := strconv.ParseInt(strconv.FormatInt(i*7919, 10), 10, 64)
			total += v % 10
		}
		return total
	})
}
