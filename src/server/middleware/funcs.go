package middleware

import (
	"context"

	"github.com/birukbelay/gocmn/src/provider/db"
)

type KeyValRevocationStore struct {
	keyValServ db.KeyValServ
}

func (r *KeyValRevocationStore) IsRevoked(ctx context.Context, sessionID string) (bool, error) {
	if sessionID == "" || r.keyValServ == nil {
		return false, nil
	}
	// Example: check key `revoked:session:<id>`
	_, exists, err := r.keyValServ.Get(ctx, "revoked:session:"+sessionID)
	if err != nil {
		return false, err // key doesn't exist => not revoked
	}
	return exists, nil
}
