package textutil

import (
	"testing"

	"golang.org/x/text/encoding/simplifiedchinese"
	"golang.org/x/text/transform"
)

func TestClean(t *testing.T) {
	gb18030, _, err := transform.String(simplifiedchinese.GB18030.NewEncoder(), "香港节点")
	if err != nil {
		t.Fatal(err)
	}
	for input, want := range map[string]string{
		gb18030:         "香港节点",
		"閬ラ仴棰嗗厛":        "遥遥领先",
		"良心云":           "良心云",
		"Tokyo Premium": "Tokyo Premium",
	} {
		if got := Clean(input); got != want {
			t.Errorf("Clean(%q) = %q, want %q", input, got, want)
		}
	}
}
