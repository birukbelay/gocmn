package crypto

import (
	"testing"

	"golang.org/x/crypto/bcrypt"
)

func TestBcryptCostAndLegacy(t *testing.T) {
	h, err := BcryptCreateHash("pw")
	if err != nil {
		t.Fatal(err)
	}
	if c, _ := bcrypt.Cost([]byte(h)); c != bcrypt.DefaultCost {
		t.Fatalf("cost %d", c)
	}
	if !BcryptPasswordsMatch("pw", h) {
		t.Fatal("no match")
	}
	old, _ := bcrypt.GenerateFromPassword([]byte("pw"), bcrypt.MinCost)
	if !BcryptPasswordsMatch("pw", string(old)) {
		t.Fatal("legacy hash must verify")
	}
}
