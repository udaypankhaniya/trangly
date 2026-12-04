package bootstrap

import (
	"fmt"

	"github.com/udaypankhaniya/trangly/internal/app"
	"github.com/udaypankhaniya/trangly/internal/config"
	"github.com/udaypankhaniya/trangly/internal/infra/db"
)

// AdminExists reports whether an admin account has already been created in
// the database at cfg.DBPath.
func AdminExists(cfg config.Config) (bool, error) {
	database, err := db.New(cfg.DBPath)
	if err != nil {
		return false, fmt.Errorf("setup: open database: %w", err)
	}
	exists, err := database.UserExists()
	closeErr := database.Close()
	if err != nil {
		return false, fmt.Errorf("setup: check admin: %w", err)
	}
	if closeErr != nil {
		return false, fmt.Errorf("setup: close database: %w", closeErr)
	}
	return exists, nil
}

// SetupAdmin opens the database and creates the admin account. It is
// intentionally minimal — it does NOT start Docker, the scheduler, or the HTTP
// server. Safe to run before the first serve.
func SetupAdmin(cfg config.Config, username, email, password string) error {
	database, err := db.New(cfg.DBPath)
	if err != nil {
		return fmt.Errorf("setup: open database: %w", err)
	}
	defer database.Close()

	authSvc, err := app.NewAuthService(database)
	if err != nil {
		return fmt.Errorf("setup: auth service: %w", err)
	}

	if err := authSvc.CreateAdmin(username, email, password); err != nil {
		return fmt.Errorf("setup: %w", err)
	}

	return nil
}
