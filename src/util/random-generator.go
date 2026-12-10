package util

import (
	"crypto/rand"
	"math/big"
)

const characters = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789"
const uniqueLooking = "ABCDEFGHJKLMNOPQRSTUVWXYZabcdefghijkmnpqrstuvwxyz23456789"
const chashing = "Il1,0oO,"

// GenerateRandomString returns a cryptographically secure random alphanumeric string.
func GenerateRandomString(length int) string {
	if length <= 0 {
		return ""
	}
	max := big.NewInt(int64(len(characters)))
	result := make([]byte, length)
	for i := range result {
		n, err := rand.Int(rand.Reader, max)
		if err != nil {
			panic("crypto/rand unavailable: " + err.Error())
		}
		result[i] = characters[n.Int64()]
	}
	return string(result)
}
