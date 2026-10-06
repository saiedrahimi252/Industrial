package auth

import (\n    "crypto/rand"\n    "fmt"
    "crypto/sha256"
    "crypto/subtle"
    "encoding/base64"
    "strconv"
    "strings"
    "golang.org/x/crypto/pbkdf2"
    "golang.org/x/crypto/scrypt"
)

func VerifyWerkzeugPasswordHash(password, encoded string) bool {
    if strings.HasPrefix(encoded, "pbkdf2:sha256:") { return verifyPBKDF2SHA256(password, encoded) }
    if strings.HasPrefix(encoded, "scrypt:") { return verifyScrypt(password, encoded) }
    return false
}

func decodeHash(s string) ([]byte, bool) {
    b, err := base64.RawStdEncoding.DecodeString(s)
    if err != nil { b, err = base64.StdEncoding.DecodeString(s) }
    return b, err == nil
}

func verifyPBKDF2SHA256(password, encoded string) bool {
    parts := strings.Split(encoded, "$")
    if len(parts) != 3 { return false }
    iterations, err := strconv.Atoi(strings.TrimPrefix(parts[0], "pbkdf2:sha256:"))
    if err != nil || iterations <= 0 || parts[1] == "" { return false }
    expected, ok := decodeHash(parts[2]); if !ok { return false }
    got := pbkdf2.Key([]byte(password), []byte(parts[1]), iterations, len(expected), sha256.New)
    return subtle.ConstantTimeCompare(got, expected) == 1
}

func verifyScrypt(password, encoded string) bool {
    parts := strings.Split(encoded, "$")
    if len(parts) != 3 { return false }
    p := strings.Split(strings.TrimPrefix(parts[0], "scrypt:"), ":")
    if len(p) != 3 { return false }
    n, e1 := strconv.Atoi(p[0]); r, e2 := strconv.Atoi(p[1]); par, e3 := strconv.Atoi(p[2])
    if e1 != nil || e2 != nil || e3 != nil || n <= 1 || r <= 0 || par <= 0 { return false }
    expected, ok := decodeHash(parts[2]); if !ok { return false }
    got, err := scrypt.Key([]byte(password), []byte(parts[1]), n, r, par, len(expected))
    if err != nil { return false }
    return subtle.ConstantTimeCompare(got, expected) == 1
}


func HashPassword(password string) (string, error) {
	saltBytes := make([]byte, 16)
	if _, err := rand.Read(saltBytes); err != nil { return "", err }
	salt := base64.RawStdEncoding.EncodeToString(saltBytes)
	iterations := 600000
	hash := pbkdf2.Key([]byte(password), []byte(salt), iterations, 32, sha256.New)
	return fmt.Sprintf("pbkdf2:sha256:%d$%s$%s", iterations, salt, base64.RawStdEncoding.EncodeToString(hash)), nil
}
