package api

import (
	"os"
	"path/filepath"
	"testing"

	"gopkg.in/yaml.v3"
)

func TestOpenAPIContractParsesAndIncludesNodeExplorer(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("..", "..", "api", "openapi.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	var document struct {
		Paths map[string]any `yaml:"paths"`
	}
	if err := yaml.Unmarshal(raw, &document); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{"/nodes", "/admin/nodes", "/admin/nodes/{id}/tags"} {
		if _, exists := document.Paths[path]; !exists {
			t.Errorf("OpenAPI path %s is missing", path)
		}
	}
}
