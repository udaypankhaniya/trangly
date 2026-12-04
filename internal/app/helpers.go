package app

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"sync"

	"github.com/google/uuid"
	"golang.org/x/crypto/bcrypt"
)

const bcryptCost = 12

// MaxPasswordLen is the maximum accepted password length in bytes, exported so
// HTTP handlers can reject oversized inputs before calling bcrypt.
const MaxPasswordLen = 1024

// ErrPasswordTooLong is returned when a password exceeds MaxPasswordLen bytes.
var ErrPasswordTooLong = errors.New("password must not exceed 1024 characters")

// dummyHash is a real bcrypt hash that Login compares against when the
// username does not exist, so an unknown username takes as long to reject as
// a wrong password. It is generated on first use.
var dummyHash = sync.OnceValue(func() string {
	h, _ := bcrypt.GenerateFromPassword([]byte("not-a-real-password"), bcryptCost)
	return string(h)
})

func bcryptHash(password string) (string, error) {
	if len(password) > MaxPasswordLen {
		return "", ErrPasswordTooLong
	}
	h, err := bcrypt.GenerateFromPassword([]byte(password), bcryptCost)
	if err != nil {
		return "", fmt.Errorf("bcrypt: %w", err)
	}
	return string(h), nil
}

func bcryptCompare(hash, password string) error {
	return bcrypt.CompareHashAndPassword([]byte(hash), []byte(password))
}

func newID() (string, error) {
	id, err := uuid.NewRandom()
	if err != nil {
		return "", fmt.Errorf("generate ID: %w", err)
	}
	return id.String(), nil
}

func base64URLJSON(v any) string {
	data, _ := json.Marshal(v)
	return base64.RawURLEncoding.EncodeToString(data)
}
