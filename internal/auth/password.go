package auth

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"golang.org/x/crypto/argon2"
)

// Argon2id parameters. 64 MiB keeps well above the OWASP floor of 19 MiB
// while staying usable on a small VPS.
type Params struct {
	Memory      uint32
	Time        uint32
	Parallelism uint8
	SaltLength  uint32
	KeyLength   uint32
}

var DefaultParams = Params{
	Memory:      64 * 1024,
	Time:        3,
	Parallelism: 2,
	SaltLength:  16,
	KeyLength:   32,
}

var ErrInvalidHash = errors.New("invalid password hash")

// HashPassword returns a PHC-formatted argon2id string.
func HashPassword(password string) (string, error) {
	return hashWith(password, DefaultParams)
}

func hashWith(password string, p Params) (string, error) {
	salt := make([]byte, p.SaltLength)
	if _, err := rand.Read(salt); err != nil {
		return "", err
	}
	key := argon2.IDKey([]byte(password), salt, p.Time, p.Memory, p.Parallelism, p.KeyLength)
	return fmt.Sprintf("$argon2id$v=%d$m=%d,t=%d,p=%d$%s$%s",
		argon2.Version, p.Memory, p.Time, p.Parallelism,
		base64.RawStdEncoding.EncodeToString(salt),
		base64.RawStdEncoding.EncodeToString(key),
	), nil
}

func VerifyPassword(password, encoded string) (bool, error) {
	p, salt, key, err := decodeHash(encoded)
	if err != nil {
		return false, err
	}
	other := argon2.IDKey([]byte(password), salt, p.Time, p.Memory, p.Parallelism, uint32(len(key)))
	return subtle.ConstantTimeCompare(key, other) == 1, nil
}

func decodeHash(encoded string) (Params, []byte, []byte, error) {
	parts := strings.Split(encoded, "$")
	if len(parts) != 6 || parts[1] != "argon2id" {
		return Params{}, nil, nil, ErrInvalidHash
	}
	var version int
	if _, err := fmt.Sscanf(parts[2], "v=%d", &version); err != nil || version != argon2.Version {
		return Params{}, nil, nil, ErrInvalidHash
	}

	var p Params
	if _, err := fmt.Sscanf(parts[3], "m=%d,t=%d,p=%d", &p.Memory, &p.Time, &p.Parallelism); err != nil {
		return Params{}, nil, nil, ErrInvalidHash
	}
	if p.Memory < 1024 || p.Memory > 256*1024 || p.Time < 1 || p.Time > 10 || p.Parallelism < 1 || p.Parallelism > 16 {
		return Params{}, nil, nil, ErrInvalidHash
	}
	salt, err := base64.RawStdEncoding.Strict().DecodeString(parts[4])
	if err != nil || len(salt) < 8 || len(salt) > 64 {
		return Params{}, nil, nil, ErrInvalidHash
	}
	key, err := base64.RawStdEncoding.Strict().DecodeString(parts[5])
	if err != nil || len(key) < 16 || len(key) > 128 {
		return Params{}, nil, nil, ErrInvalidHash
	}
	p.SaltLength = uint32(len(salt))
	p.KeyLength = uint32(len(key))
	return p, salt, key, nil
}

// DummyVerify burns the same work as a real verification. Login calls it when
// the username does not exist so response time does not reveal account state.
func DummyVerify(password string) {
	key := argon2.IDKey([]byte(password), []byte("hili-dummy-salt"), DefaultParams.Time,
		DefaultParams.Memory, DefaultParams.Parallelism, DefaultParams.KeyLength)
	_ = key
}

const apiKeyPrefix = "hk1_"

// GenerateAPIKey returns a key shown to the user once, plus its argon2id hash.
func GenerateAPIKey() (plain string, hash string, err error) {
	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		return "", "", err
	}
	plain = apiKeyPrefix + base64.RawURLEncoding.EncodeToString(buf)
	hash, err = HashPassword(plain)
	if err != nil {
		return "", "", err
	}
	return plain, hash, nil
}

func VerifyAPIKey(plain, hash string) bool {
	if hash == "" {
		return false
	}
	ok, err := VerifyPassword(plain, hash)
	return err == nil && ok
}

func ValidUsername(name string) error {
	n := 0
	for _, r := range name {
		n++
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9':
		case r == '_' || r == '-' || r == '.':
		case r > 0x7f && (isLetter(r) || isDigit(r)):
		default:
			return errors.New("账号名只能包含字母、数字、点、下划线或连字符")
		}
	}
	if n < 2 || n > 24 {
		return errors.New("账号名长度需为 2 到 24 个字符")
	}
	if strings.HasPrefix(name, ".") || strings.HasSuffix(name, ".") {
		return errors.New("账号名不能以点开头或结尾")
	}
	return nil
}

func ValidPassword(p string) error {
	if len(p) < 8 {
		return errors.New("密码至少 8 个字符")
	}
	if len(p) > 128 {
		return errors.New("密码最多 128 字节")
	}
	return nil
}

func isLetter(r rune) bool {
	return (r >= 0x4e00 && r <= 0x9fff) || // CJK unified
		(r >= 0x3040 && r <= 0x30ff) || // kana
		(r >= 0xac00 && r <= 0xd7af) || // hangul
		(r >= 0x0400 && r <= 0x04ff) // cyrillic
}

func isDigit(r rune) bool {
	return r >= 0x0660 && r <= 0x0669
}

func Atoi64(s string) (int64, error) {
	return strconv.ParseInt(s, 10, 64)
}
