package parser

import "testing"

func TestUserInfoRemaining(t *testing.T) {
	info, err := ParseUserInfo("upload=10; download=20; total=100; expire=1893456000")
	if err != nil {
		t.Fatal(err)
	}
	if remaining := info.Remaining(); remaining == nil || *remaining != 70 {
		t.Fatalf("remaining=%v", remaining)
	}
	if info.Expire == nil || info.Expire.Unix() != 1893456000 {
		t.Fatal("expire was not parsed")
	}
}

func TestUserInfoSaturatesUsedTraffic(t *testing.T) {
	info, _ := ParseUserInfo("upload=80;download=30;total=100")
	if remaining := info.Remaining(); remaining == nil || *remaining != 0 {
		t.Fatalf("remaining=%v", remaining)
	}
}
