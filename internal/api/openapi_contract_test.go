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
		Paths      map[string]map[string]any `yaml:"paths"`
		Components struct {
			Schemas map[string]any `yaml:"schemas"`
		} `yaml:"components"`
	}
	if err := yaml.Unmarshal(raw, &document); err != nil {
		t.Fatal(err)
	}
	for path, methods := range map[string][]string{
		"/auth/password":                  {"post"},
		"/nodes":                          {"get"},
		"/admin/nodes":                    {"get", "post"},
		"/admin/nodes/{id}":               {"get", "patch", "delete"},
		"/admin/nodes/{id}/override":      {"delete"},
		"/admin/nodes/{id}/tags":          {"put"},
		"/admin/node-groups":              {"get"},
		"/admin/node-probes/capabilities": {"get"},
		"/admin/node-probes":              {"post"},
		"/admin/node-probes/{id}":         {"get", "delete"},
		"/admin/profiles":                 {"get", "post"},
		"/admin/profiles/{id}":            {"patch", "delete"},
		"/admin/providers/{id}":           {"patch", "delete"},
		"/admin/shortlink-providers/{id}": {"patch", "delete"},
		"/admin/rules/import/preview":     {"post"},
		"/admin/rules/import":             {"post"},
		"/admin/rules/{id}/default":       {"post"},
		"/s/{token}":                      {"get"},
	} {
		operations, exists := document.Paths[path]
		if !exists {
			t.Errorf("OpenAPI path %s is missing", path)
			continue
		}
		for _, method := range methods {
			if _, exists := operations[method]; !exists {
				t.Errorf("OpenAPI operation %s %s is missing", method, path)
			}
		}
	}
	for _, schema := range []string{"NodeCreate", "NodePatch", "NodeDetail", "NodeGroup", "ProbeRequest", "ProbeOptions", "ProbeMeasurement", "ProbeNodeResult", "ProbeJob", "ProbeCapabilities", "ProfileSelection", "ProfileCreate", "ProfilePatch", "ProviderNodeGroup", "SourceSummary", "Dashboard", "RuleTemplate", "RuleImportRequest", "RuleImportResult", "ClashRoutingPayload", "RoutingGroup"} {
		if _, exists := document.Components.Schemas[schema]; !exists {
			t.Errorf("OpenAPI schema %s is missing", schema)
		}
	}
}
