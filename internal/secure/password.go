package secure

import (
	"bytes"
	"crypto/subtle"
	"encoding/base64"
	"golang.org/x/crypto/argon2"
	"strings"
	"unicode/utf8"
)

// Fixed parameters prevent a malformed configuration from allocating arbitrary memory.
const passwordPrefix = "$argon2id$v=19$m=65536,t=3,p=1$"

type Operator struct {
	name                   string
	salt, hash, sessionKey []byte
}

func ParseOperator(name, encoded string) *Operator {
	if strings.TrimSpace(name) == "" || len(name) > 128 || !strings.HasPrefix(encoded, passwordPrefix) {
		return nil
	}
	s, h, ok := strings.Cut(strings.TrimPrefix(encoded, passwordPrefix), "$")
	salt, e1 := base64.RawStdEncoding.DecodeString(s)
	hash, e2 := base64.RawStdEncoding.DecodeString(h)
	if !ok || e1 != nil || e2 != nil || len(salt) != 16 || len(hash) != 32 {
		return nil
	}
	return &Operator{name: name, salt: salt, hash: hash, sessionKey: Digest("admin-session-v2\x00" + name + "\x00" + encoded)}
}

func derivePassword(password, salt []byte) []byte {
	return argon2.IDKey(password, salt, 3, 64*1024, 1, 32)
}

// Verify always computes the password hash, including for unknown usernames.
func (o *Operator) Verify(name, password string) (known, valid bool) {
	hash := derivePassword([]byte(password), o.salt)
	userMatch := subtle.ConstantTimeCompare(Digest(name), Digest(o.name))
	passwordMatch := subtle.ConstantTimeCompare(hash, o.hash)
	return userMatch == 1, userMatch&passwordMatch == 1 && ValidPassword([]byte(password))
}

func EncodePassword(password []byte) string {
	salt := RandomBytes()[:16]
	enc := base64.RawStdEncoding.EncodeToString
	return passwordPrefix + enc(salt) + "$" + enc(derivePassword(password, salt))
}

func ValidPassword(password []byte) bool {
	return utf8.Valid(password) && utf8.RuneCount(password) >= 15 && len(password) <= 1024 && len(bytes.TrimSpace(password)) != 0
}

func (o *Operator) SessionID(value string) []byte { return MAC(o.sessionKey, value) }
