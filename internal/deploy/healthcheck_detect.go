package deploy

import (
	"fmt"
	"os"
	"path/filepath"

	"gopkg.in/yaml.v3"

	"github.com/udaypankhaniya/trangly/internal/domain"
)

// DetectMode parses the compose file at composePath and picks the health
// check mode: HTTP when a service publishes ports, TCP when a service only has
// a native healthcheck, and None when neither is found.
func DetectMode(workspaceDir, composePath string) (string, error) {
	data, err := os.ReadFile(filepath.Join(workspaceDir, composePath)) //nolint:gosec
	if err != nil {
		return domain.HealthModeNone, fmt.Errorf("healthcheck_detect: read compose file: %w", err)
	}

	var compose composeFile
	if err := yaml.Unmarshal(data, &compose); err != nil {
		return domain.HealthModeNone, fmt.Errorf("healthcheck_detect: parse compose file: %w", err)
	}

	mode := domain.HealthModeNone
	for _, svc := range compose.Services {
		if len(svc.Ports) > 0 {
			return domain.HealthModeHTTP, nil
		}
		if svc.Healthcheck != nil && !svc.Healthcheck.Disable {
			mode = domain.HealthModeTCP
		}
	}
	return mode, nil
}

// --- YAML parsing types ---

type composeFile struct {
	Services map[string]composeService `yaml:"services"`
}

type composeService struct {
	Ports       []any               `yaml:"ports"`
	Healthcheck *composeHealthcheck `yaml:"healthcheck"`
}

type composeHealthcheck struct {
	Disable bool `yaml:"disable"`
}
