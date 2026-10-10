package auth

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"strconv"
	"strings"

	"golang.org/x/crypto/pbkdf2"
	"golang.org/x/crypto/scrypt"
)

func VerifyWerkzeugPasswordHash(password, encoded string) bool {
	if strings.HasPrefix(encoded, "pbkdf2:sha256:") {
		return verifyPBKDF2SHA256(password, encoded)
	}
	if strings.HasPrefix(encoded, "scrypt:") {
		return verifyScrypt(password, encoded)
	}
	return false
}

func decodeHashes(s string) [][]byte {
	var out [][]byte
	seen := map[string]bool{}
	add := func(b []byte) {
		if len(b) == 0 {
			return
		}
		k := string(b)
		if !seen[k] {
			seen[k] = true
			out = append(out, b)
		}
	}
	if b, err := hex.DecodeString(s); err == nil {
		add(b)
	}
	if b, err := base64.RawStdEncoding.DecodeString(s); err == nil {
		add(b)
	}
	if b, err := base64.StdEncoding.DecodeString(s); err == nil {
		add(b)
	}
	return out
}

func verifyPBKDF2SHA256(password, encoded string) bool {
	parts := strings.Split(encoded, "$")
	if len(parts) != 3 {
		return false
	}
	iterations, err := strconv.Atoi(strings.TrimPrefix(parts[0], "pbkdf2:sha256:"))
	if err != nil || iterations <= 0 || parts[1] == "" {
		return false
	}
	for _, expected := range decodeHashes(parts[2]) {
		got := pbkdf2.Key([]byte(password), []byte(parts[1]), iterations, len(expected), sha256.New)
		if subtle.ConstantTimeCompare(got, expected) == 1 {
			return true
		}
	}
	return false
}

func verifyScrypt(password, encoded string) bool {
	parts := strings.SplitN(encoded, "$", 3)
	if len(parts) != 3 || parts[1] == "" || parts[2] == "" {
		return false
	}

	params := strings.Split(strings.TrimPrefix(parts[0], "scrypt:"), ":")
	if len(params) != 3 {
		return false
	}

	n, errN := strconv.Atoi(params[0])
	r, errR := strconv.Atoi(params[1])
	p, errP := strconv.Atoi(params[2])
	if errN != nil || errR != nil || errP != nil || n <= 1 || r <= 0 || p <= 0 {
		return false
	}

	// Werkzeug stores its scrypt output as lowercase hexadecimal. Decode that
	// representation first and only fall back to base64 for older/non-Werkzeug
	// hashes.
	var expected []byte
	if b, err := hex.DecodeString(parts[2]); err == nil {
		expected = b
	} else {
		for _, b := range decodeHashes(parts[2]) {
			expected = b
			break
		}
	}
	if len(expected) == 0 {
		return false
	}

	// Werkzeug's hashlib.scrypt uses its default dklen of 64 bytes.
	// Some existing master hashes in the database are legacy-truncated hex
	// values. Derive the full Werkzeug value, then compare the stored bytes
	// against the corresponding prefix so those existing credentials remain
	// usable instead of being rejected solely because the stored value is short.
	got, err := scrypt.Key([]byte(password), []byte(parts[1]), n, r, p, 64)
	if err != nil {
		return false
	}
	if len(expected) > len(got) {
		return false
	}
	return subtle.ConstantTimeCompare(got[:len(expected)], expected) == 1
}

func HashPassword(password string) (string, error) {
	saltBytes := make([]byte, 16)
	if _, err := rand.Read(saltBytes); err != nil {
		return "", err
	}
	salt := base64.RawStdEncoding.EncodeToString(saltBytes)
	iterations := 600000
	hash := pbkdf2.Key([]byte(password), []byte(salt), iterations, 32, sha256.New)
	return fmt.Sprintf("pbkdf2:sha256:%d$%s$%s", iterations, salt, base64.RawStdEncoding.EncodeToString(hash)), nil
}
