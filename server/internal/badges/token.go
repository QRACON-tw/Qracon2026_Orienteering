// Package badges creates opaque tokens for the NFC badge landing pages.
package badges

import (
	"crypto/rand"
	"encoding/binary"
	"errors"
)

const crockfordBase32 = "0123456789ABCDEFGHJKMNPQRSTVWXYZ"

// NewToken returns a 50-bit, 10-character Crockford Base32 token.
func NewToken() (string, error) {
	var entropy [8]byte
	if _, err := rand.Read(entropy[:]); err != nil {
		return "", errors.New("badge token random source is unavailable")
	}
	value := binary.BigEndian.Uint64(entropy[:])
	token := make([]byte, 10)
	for index := range token {
		shift := uint(59 - index*5)
		token[index] = crockfordBase32[(value>>shift)&31]
	}
	return string(token), nil
}
