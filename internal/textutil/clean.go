package textutil

import (
	"strings"
	"unicode/utf8"

	"golang.org/x/text/encoding/simplifiedchinese"
	"golang.org/x/text/transform"
)

var mojibakeMarkers = []string{
	"锟斤拷", "閬", "棰", "嗗", "厛", "鐨", "勪", "簡", "鍙", "戞", "湁", "鈥", "馃",
}

func Clean(value string) string {
	if !utf8.ValidString(value) {
		decoded, _, err := transform.String(simplifiedchinese.GB18030.NewDecoder(), value)
		if err == nil && utf8.ValidString(decoded) {
			return decoded
		}
		return strings.ToValidUTF8(value, "")
	}
	if !looksMojibake(value) {
		return value
	}
	encoded, _, err := transform.String(simplifiedchinese.GB18030.NewEncoder(), value)
	if err == nil && utf8.ValidString(encoded) {
		return encoded
	}
	return value
}

func looksMojibake(value string) bool {
	for _, marker := range mojibakeMarkers {
		if strings.Contains(value, marker) {
			return true
		}
	}
	return false
}
