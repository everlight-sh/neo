// AES-128-GCM over records of the size given first, rounds times; mode 0
// seals, mode 1 opens one sealed record again and again. The key schedule is
// rebuilt for every record, as bench/aes/gcm.neo does; mode 2 and 3 are seal
// and open with one schedule kept, which is how crypto/tls uses it.
package main

import (
	"crypto/aes"
	"crypto/cipher"
	"fmt"
	"os"
	"strconv"
)

func gcm(key []byte) cipher.AEAD {
	block, err := aes.NewCipher(key)
	if err != nil {
		panic(err)
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		panic(err)
	}
	return aead
}

func main() {
	size, _ := strconv.Atoi(os.Args[1])
	rounds, _ := strconv.Atoi(os.Args[2])
	mode, _ := strconv.Atoi(os.Args[3])
	key := []byte("0123456789abcdef")
	aad := []byte{0x17, 0x03, 0x03, 0x40, 0x11}
	text := make([]byte, size)
	for i := range text {
		text[i] = byte(i*31 + 7)
	}
	zero := make([]byte, 12)
	sealed := gcm(key).Seal(nil, zero, text, aad)
	kept := gcm(key)
	out := make([]byte, 0, size+16)
	total, mark := 0, byte(0)
	for r := 0; r < rounds; r++ {
		aead := kept
		if mode < 2 {
			aead = gcm(key)
		}
		if mode%2 == 0 {
			nonce := append([]byte{0, 0, 0, 0}, []byte(strconv.Itoa(100000000 + r))[1:9]...)
			out = aead.Seal(out[:0], nonce, text, aad)
		} else {
			var err error
			out, err = aead.Open(out[:0], zero, sealed, aad)
			if err != nil {
				panic(err)
			}
		}
		total += len(out)
		mark ^= out[r%size]
	}
	fmt.Println(total, mark)
}
