package ccsession

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"math/big"
)

//nolint:gochecknoglobals // a read-only table, or a seam the tests replace
var adjectives = []string{
	"ancient", "bold", "bright", "calm", "clever", "cool", "crimson", "daring", "eager", "fast", "fierce",
	"gentle", "golden", "happy", "hidden", "iron", "keen", "lively", "mighty", "nimble", "pale", "proud",
	"quick", "rapid", "sharp", "silent", "smooth", "steady", "swift", "vivid", "warm", "wild",
}

//nolint:gochecknoglobals // a read-only table, or a seam the tests replace
var nouns = []string{
	"arrow", "badge", "beacon", "blade", "brook", "castle", "cedar", "cloud", "comet", "crest", "dawn",
	"drift", "eagle", "ember", "falcon", "flame", "forge", "gale", "grove", "harbor", "hawk", "jade",
	"kettle", "lance", "maple", "marsh", "needle", "oak", "pearl", "pine", "ridge", "river", "rune",
	"sage", "shade", "spark", "stone", "thorn", "tower", "wave",
}

func sameUUID(a, b *string) bool {
	if a == nil || b == nil {
		return a == b
	}

	return *a == *b
}

func describeUUID(u *string) string {
	if u == nil {
		return "null"
	}

	return *u
}

func orDefault(v, def string) string {
	if v == "" {
		return def
	}

	return v
}

func randomHex(prefix string, nBytes int) (string, error) {
	b := make([]byte, nBytes)

	_, err := rand.Read(b)
	if err != nil {
		return "", fmt.Errorf("ccsession: random id: %w", err)
	}

	return prefix + hex.EncodeToString(b), nil
}

func randomUUID() (string, error) {
	var b [16]byte

	_, err := rand.Read(b[:])
	if err != nil {
		return "", fmt.Errorf("ccsession: random uuid: %w", err)
	}

	b[6] = b[6]&uuidKeepLow4 | uuidVersion4Bits
	b[8] = b[8]&uuidKeepLow6 | uuidVariantBits
	h := hex.EncodeToString(b[:])

	return h[0:8] + "-" + h[8:12] + "-" + h[12:16] + "-" + h[16:20] + "-" + h[20:], nil
}

func generateSlug() (string, error) {
	pick := func(words []string) (string, error) {
		n, err := rand.Int(rand.Reader, big.NewInt(int64(len(words))))
		if err != nil {
			return "", fmt.Errorf("ccsession: slug: %w", err)
		}

		return words[n.Int64()], nil
	}

	a, err := pick(adjectives)
	if err != nil {
		return "", err
	}

	b, err := pick(adjectives)
	if err != nil {
		return "", err
	}

	n, err := pick(nouns)
	if err != nil {
		return "", err
	}

	return a + "-" + b + "-" + n, nil
}

// Bits of an RFC 4122 version 4 UUID: the masks keep the free bits, the others set the version and the variant.
const (
	uuidKeepLow4     = 0x0f
	uuidKeepLow6     = 0x3f
	uuidVersion4Bits = 0x40
	uuidVariantBits  = 0x80
)

// Random bytes in the ids of synthesized records, as Claude Code writes them.
const (
	syntheticIDBytes     = 12
	syntheticToolIDBytes = 10
)
