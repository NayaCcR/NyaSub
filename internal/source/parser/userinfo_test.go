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

func TestUserInfoIgnoresExtensionsAndAllowsNoExpiry(t *testing.T) {
	info, err := ParseUserInfo("plan=Premium; UPLOAD=0, download=20; total=100; expire=0")
	if err != nil {
		t.Fatal(err)
	}
	if got := info.Remaining(); got == nil || *got != 80 || info.Expire != nil {
		t.Fatalf("unexpected user info: %+v", info)
	}
}

func TestUserInfoEmptyExpiryKeepsTraffic(t *testing.T) {
	for _, header := range []string{
		"upload=10; download=20; total=100",
		"upload=10; download=20; total=100; expire=",
		"expire=; upload=10; download=20; total=100",
		"upload=10; expire=   ; download=20; total=100",
		"upload=10; download=20; total=100; expire=0",
		"upload=10; download=20; total=100; expire=null",
	} {
		t.Run(header, func(t *testing.T) {
			info, err := ParseUserInfo(header)
			if err != nil {
				t.Fatal(err)
			}
			if remaining := info.Remaining(); remaining == nil || *remaining != 70 || info.Expire != nil || !info.HasStats() {
				t.Fatalf("no-expiry traffic was lost: %+v", info)
			}
		})
	}
}

func TestUserInfoRejectsInvalidKnownFields(t *testing.T) {
	for _, header := range []string{"upload=", "download=", "total=", "upload=-1", "download=bad", "total=9223372036854775808", "expire=bad", "expire=-1", "expire=253402300800"} {
		t.Run(header, func(t *testing.T) {
			if _, err := ParseUserInfo(header); err == nil {
				t.Fatal("expected invalid metadata to be rejected")
			}
		})
	}
}

func TestUserInfoDoesNotInventMissingCounters(t *testing.T) {
	info, err := ParseUserInfo("download=20;total=100")
	if err != nil || info.Remaining() != nil {
		t.Fatalf("partial statistics must stay unknown: %+v, %v", info, err)
	}
}
