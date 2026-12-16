// Sign an immutable release lock with a hex-encoded Ed25519 seed from stdin.
package main

import (
	"crypto/ed25519"
	"encoding/hex"
	"fmt"
	"io"
	"log"
	"os"
	"strings"
)

func main() {
	if len(os.Args) != 2 {
		log.Fatal("usage: sign-lock PATH/TO/tarsc.lock < seed.hex")
	}
	data, err := os.ReadFile(os.Args[1])
	if err != nil {
		log.Fatal(err)
	}
	input, err := io.ReadAll(io.LimitReader(os.Stdin, 128))
	if err != nil {
		log.Fatal(err)
	}
	seed, err := hex.DecodeString(strings.TrimSpace(string(input)))
	if err != nil || len(seed) != ed25519.SeedSize {
		log.Fatal("expected a 32-byte hex seed")
	}
	key := ed25519.NewKeyFromSeed(seed)
	if err = os.WriteFile(os.Args[1]+".sig", ed25519.Sign(key, data), 0644); err != nil {
		log.Fatal(err)
	}
	fmt.Printf("%x\n", []byte(key.Public().(ed25519.PublicKey)))
}
