package config

import (
	"path/filepath"
	"testing"
)

func TestProbeConfigurationSurvivesSettingsSaveAndEnvOverride(t *testing.T) {
	t.Setenv("NYASUB_PROBE_CORE_PATH", "")
	t.Setenv("NYASUB_PROBE_WORK_DIR", "")
	path := filepath.Join(t.TempDir(), "config.yaml")
	cfg, err := Load("")
	if err != nil {
		t.Fatal(err)
	}
	cfg.Probe = Probe{CorePath: "/opt/nyasub/mihomo", WorkDir: "/var/lib/nyasub/probes"}
	if err := Save(path, cfg); err != nil {
		t.Fatal(err)
	}
	saved, err := Load(path)
	if err != nil || saved.Probe != cfg.Probe {
		t.Fatalf("probe configuration lost: %v", err)
	}
	t.Setenv("NYASUB_PROBE_CORE_PATH", "/custom/mihomo")
	t.Setenv("NYASUB_PROBE_WORK_DIR", "/custom/probes")
	override, err := Load(path)
	if err != nil || override.Probe.CorePath != "/custom/mihomo" || override.Probe.WorkDir != "/custom/probes" {
		t.Fatal("probe environment override failed", err)
	}
}
