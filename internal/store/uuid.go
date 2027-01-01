package store

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
)

// newUUID returns a random 32-character hex identifier used for sync-stable
// transaction and goal identity.
func newUUID() (string, error) {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", fmt.Errorf("generate uuid: %w", err)
	}
	return hex.EncodeToString(b[:]), nil
}
