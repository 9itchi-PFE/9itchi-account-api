package services

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
)

const trackingIDLength = 16

// TrackingKey is the key of the tracking ids: TRACKING_ID_KEY when set, else derived from the JWT secret (so the
// ids change if ITCHI_SECRET_KEY is ever rotated: set TRACKING_ID_KEY to keep them stable).
func TrackingKey(configured, secretKey string) []byte {
	if configured != "" {
		return []byte(configured)
	}
	m := hmac.New(sha256.New, []byte(secretKey))
	m.Write([]byte("9itchi/tracking-id/v1"))
	return m.Sum(nil)
}

// TrackingID is the pseudonymous id a student carries in analytics: HMAC-SHA256(key, user id), first 16 hex
// characters. The client sends it to Umami instead of the user id; only the server can compute it.
func TrackingID(key []byte, userID string) string {
	m := hmac.New(sha256.New, key)
	m.Write([]byte(userID))
	return hex.EncodeToString(m.Sum(nil))[:trackingIDLength]
}
