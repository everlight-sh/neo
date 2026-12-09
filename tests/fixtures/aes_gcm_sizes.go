// The digest tests/fixtures/aes_gcm_sizes.neo must print: the same keys,
// nonces, associated data and texts sealed with Go's crypto/cipher.
//   go run aes_gcm_sizes.go
package main

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/sha256"
	"fmt"
)

func main() {
	sizes := []int{0, 1, 15, 16, 17, 31, 127, 128, 129, 255, 256, 257, 511, 1023, 1024, 1025, 1039, 1040, 1279, 1280, 1281, 1535, 2047, 2048, 4095, 4096, 4113, 16384, 16385, 16401, 20000, 70001}
	extras := []int{0, 5, 13, 37}
	key := make([]byte, 16)
	for i := range key {
		key[i] = byte(i*7 + 3)
	}
	block, _ := aes.NewCipher(key)
	aead, _ := cipher.NewGCM(block)
	sum := sha256.New()
	for _, size := range sizes {
		for _, extra := range extras {
			nonce := make([]byte, 12)
			for i := range nonce {
				nonce[i] = byte(size*5 + extra + i)
			}
			aad := make([]byte, extra)
			for i := range aad {
				aad[i] = byte(i*13 + 1)
			}
			text := make([]byte, size)
			for i := range text {
				text[i] = byte(i*31 + size)
			}
			sum.Write(aead.Seal(nil, nonce, text, aad))
		}
	}
	fmt.Printf("AES-GCM sizes OK %d %x\n", len(sizes)*len(extras), sum.Sum(nil))
}
