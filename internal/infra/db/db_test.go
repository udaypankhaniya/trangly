package db

import (
	"errors"
	"path/filepath"
	"testing"
	"time"
)

// TestPragmasApplied checks that the DSN pragmas take effect: WAL mode, and
// foreign keys so deleting a project cascades to its deploy jobs.
func TestPragmasApplied(t *testing.T) {
	database, err := New(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer database.Close()

	var journalMode string
	if err := database.QueryRow(`PRAGMA journal_mode`).Scan(&journalMode); err != nil {
		t.Fatal(err)
	}
	if journalMode != "wal" {
		t.Errorf("journal_mode = %q, want wal", journalMode)
	}

	project := &ProjectRow{ID: "p1", Name: "demo", RepoFullName: "o/demo", DefaultBranch: "main", ComposePath: "docker-compose.yml", DeployMode: "rebuild"}
	if err := database.InsertProject(project); err != nil {
		t.Fatal(err)
	}
	job := &DeployJobRow{ID: "j1", ProjectID: "p1", CommitSHA: "abc1234", Branch: "main", Status: "pending", EstimateSource: "bootstrap", QueuedAt: time.Now().UTC()}
	if err := database.InsertJob(job); err != nil {
		t.Fatal(err)
	}

	if err := database.DeleteProject("p1"); err != nil {
		t.Fatal(err)
	}
	if _, err := database.GetJob("j1"); !errors.Is(err, ErrNotFound) {
		t.Errorf("GetJob after project delete: err = %v, want ErrNotFound (cascade)", err)
	}
}
