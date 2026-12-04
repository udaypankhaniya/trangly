package bootstrap

import (
	"testing"

	"github.com/udaypankhaniya/trangly/internal/config"
)

func TestAdminExists(t *testing.T) {
	cfg, err := config.Load(t.TempDir(), 0)
	if err != nil {
		t.Fatal(err)
	}

	exists, err := AdminExists(cfg)
	if err != nil {
		t.Fatalf("AdminExists: %v", err)
	}
	if exists {
		t.Fatal("AdminExists = true on a fresh data dir, want false")
	}

	if err := SetupAdmin(cfg, "admin", "admin@example.com", "password123"); err != nil {
		t.Fatalf("SetupAdmin: %v", err)
	}

	exists, err = AdminExists(cfg)
	if err != nil {
		t.Fatalf("AdminExists: %v", err)
	}
	if !exists {
		t.Error("AdminExists = false after SetupAdmin, want true")
	}
}
