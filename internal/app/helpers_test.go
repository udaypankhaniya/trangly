package app

import (
	"testing"

	"golang.org/x/crypto/bcrypt"
)

// TestDummyHashIsRealBcrypt checks that the hash Login compares unknown
// usernames against is a valid bcrypt hash at the normal cost, so the
// comparison takes as long as a real one.
func TestDummyHashIsRealBcrypt(t *testing.T) {
	cost, err := bcrypt.Cost([]byte(dummyHash()))
	if err != nil {
		t.Fatalf("dummyHash is not a valid bcrypt hash: %v", err)
	}
	if cost != bcryptCost {
		t.Errorf("dummyHash cost = %d, want %d", cost, bcryptCost)
	}
}

func TestIsComposeFile(t *testing.T) {
	tests := map[string]bool{
		"docker-compose.yml":      true,
		"docker-compose.yaml":     true,
		"compose.yml":             true,
		"compose.yaml":            true,
		"docker-compose.prod.yml": true,
		"compose.override.yaml":   true,
		"Dockerfile":              false,
		"docker-compose.json":     false,
		"my-compose.yml":          false,
		"config.yml":              false,
	}
	for name, want := range tests {
		if got := isComposeFile(name); got != want {
			t.Errorf("isComposeFile(%q) = %v, want %v", name, got, want)
		}
	}
}
