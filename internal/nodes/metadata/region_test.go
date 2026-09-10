package metadata

import "testing"

func TestInfer(t *testing.T) {
	cases := map[string]string{
		"🇯🇵 Tokyo-01":     "JP",
		"香港 IEPL":         "HK",
		"Los Angeles":     "US",
		"unknown node":    "OTHER",
		"🇦🇷 Argentina-01": "AR",
		"阿根廷中转":           "AR",
		"Buenos Aires":    "AR",
		"🇹🇷 Türkiye-01":   "TR",
		"土耳其家宽":           "TR",
		"Istanbul":        "TR",
		"JP 01":           "JP",
		"HK-01":           "HK",
		"US_1":            "US",
		"ar-vless":        "AR",
		"TR / hysteria2":  "TR",
		"plain-node":      "OTHER",
		"DEtails":         "OTHER",
		"traceroute":      "OTHER",
		"Singapore":       "SG",
	}
	for name, want := range cases {
		if got := Infer(name).Code; got != want {
			t.Errorf("Infer(%q) = %s, want %s", name, got, want)
		}
	}
}
