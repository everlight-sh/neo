// The digest tests/fixtures/ed25519.neo prints, from Go's crypto/ed25519.
package main

import (
	"crypto/ed25519"
	"crypto/sha256"
	"fmt"
)

func main() {
	sizes := []int{0, 1, 2, 31, 32, 33, 63, 64, 65, 127, 200, 1000}
	for k := 0; k < 188; k++ {
		sizes = append(sizes, k%131)
	}
	sum := sha256.New()
	for c, size := range sizes {
		seed := make([]byte, 32)
		for j := range seed {
			seed[j] = byte(c*37 + j*11 + 5)
		}
		message := make([]byte, size)
		for j := range message {
			message[j] = byte(c + j*7)
		}
		key := ed25519.NewKeyFromSeed(seed)
		sum.Write(key.Public().(ed25519.PublicKey))
		sum.Write(ed25519.Sign(key, message))
	}
	fmt.Printf("%x\n", sum.Sum(nil))
}
