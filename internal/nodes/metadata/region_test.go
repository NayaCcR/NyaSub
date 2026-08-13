package metadata

import "testing"

func TestInfer(t *testing.T) {
	cases := map[string]string{
		"🇯🇵 Tokyo-01":  "JP",
		"香港 IEPL":      "HK",
		"Los Angeles":  "US",
		"unknown node": "OTHER",
	}
	for name, want := range cases {
		if got := Infer(name).Code; got != want {
			t.Errorf("Infer(%q) = %s, want %s", name, got, want)
		}
	}
}
