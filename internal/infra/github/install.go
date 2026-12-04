package github

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
)

// GetInstallationToken exchanges a GitHub App JWT for a short-lived installation access token.
func (a *App) GetInstallationToken(ctx context.Context, installationID int64) (string, error) {
	appJWT, err := signAppJWT(a.AppID, a.Key)
	if err != nil {
		return "", fmt.Errorf("github: sign JWT: %w", err)
	}

	url := fmt.Sprintf("https://api.github.com/app/installations/%d/access_tokens", installationID)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, nil)
	if err != nil {
		return "", fmt.Errorf("github: GetInstallationToken request: %w", err)
	}
	setHeaders(req, appJWT)

	resp, err := httpClient.Do(req)
	if err != nil {
		return "", fmt.Errorf("github: GetInstallationToken: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusCreated {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, maxErrorBody))
		return "", newAPIError(resp, body)
	}

	var result struct {
		Token string `json:"token"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return "", fmt.Errorf("github: GetInstallationToken decode: %w", err)
	}
	return result.Token, nil
}

// DeleteInstallation removes a GitHub App installation via the API (best-effort).
// Uses JWT auth (app-level, not installation token).
func (a *App) DeleteInstallation(ctx context.Context, installationID int64) error {
	appJWT, err := signAppJWT(a.AppID, a.Key)
	if err != nil {
		return fmt.Errorf("github: sign JWT: %w", err)
	}

	url := fmt.Sprintf("https://api.github.com/app/installations/%d", installationID)
	req, err := http.NewRequestWithContext(ctx, http.MethodDelete, url, nil)
	if err != nil {
		return fmt.Errorf("github: DeleteInstallation request: %w", err)
	}
	setHeaders(req, appJWT)

	resp, err := httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("github: DeleteInstallation: %w", err)
	}
	defer resp.Body.Close()

	// 204 = success, 404 = already gone — both are fine.
	if resp.StatusCode != http.StatusNoContent && resp.StatusCode != http.StatusNotFound {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, maxErrorBody))
		return newAPIError(resp, body)
	}
	return nil
}
