package secure

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
)

func RandomBytes() []byte    { b := make([]byte, 32); rand.Read(b); return b }
func Token() string          { return base64.RawURLEncoding.EncodeToString(RandomBytes()) }
func Digest(s string) []byte { sum := sha256.Sum256([]byte(s)); return sum[:] }
func MAC(key []byte, s string) []byte {
	h := hmac.New(sha256.New, key)
	h.Write([]byte(s))
	return h.Sum(nil)
}
