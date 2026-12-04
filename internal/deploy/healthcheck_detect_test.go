package deploy

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/udaypankhaniya/trangly/internal/domain"
)

func TestDetectMode(t *testing.T) {
	tests := []struct {
		name    string
		compose string
		want    string
	}{
		{
			name:    "published_port",
			compose: "services:\n  web:\n    image: nginx\n    ports:\n      - \"8080:80\"\n",
			want:    domain.HealthModeHTTP,
		},
		{
			name:    "healthcheck_only",
			compose: "services:\n  worker:\n    image: app\n    healthcheck:\n      test: [\"CMD\", \"true\"]\n",
			want:    domain.HealthModeTCP,
		},
		{
			name:    "healthcheck_disabled",
			compose: "services:\n  worker:\n    image: app\n    healthcheck:\n      disable: true\n",
			want:    domain.HealthModeNone,
		},
		{
			name:    "port_wins_over_healthcheck",
			compose: "services:\n  worker:\n    image: app\n    healthcheck:\n      test: [\"CMD\", \"true\"]\n  web:\n    image: nginx\n    ports:\n      - \"80\"\n",
			want:    domain.HealthModeHTTP,
		},
		{
			name:    "nothing",
			compose: "services:\n  worker:\n    image: app\n",
			want:    domain.HealthModeNone,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			if err := os.WriteFile(filepath.Join(dir, "docker-compose.yml"), []byte(tt.compose), 0o600); err != nil {
				t.Fatal(err)
			}
			got, err := DetectMode(dir, "docker-compose.yml")
			if err != nil {
				t.Fatal(err)
			}
			if got != tt.want {
				t.Errorf("DetectMode = %q, want %q", got, tt.want)
			}
		})
	}
}
