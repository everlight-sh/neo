// The digest tests/fixtures/aes256.neo prints, from Go's crypto/aes and crypto/cipher.
package main

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/sha256"
	"fmt"
)

func main() {
	key := make([]byte, 32)
	for i := range key {
		key[i] = byte(i*7 + 3)
	}
	block, _ := aes.NewCipher(key)
	gcm, _ := cipher.NewGCM(block)
	sum := sha256.New()
	for _, size := range []int{0, 1, 15, 16, 17, 31, 32, 33, 64, 100, 255} {
		for _, extra := range []int{0, 5, 20} {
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
			sum.Write(gcm.Seal(nil, nonce, text, aad))
		}
	}
	fmt.Printf("%x\n", sum.Sum(nil))
}
