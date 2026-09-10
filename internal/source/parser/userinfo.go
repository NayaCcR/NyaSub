package parser

import (
	"fmt"
	"strconv"
	"strings"
	"time"
)

type UserInfo struct {
	Upload   *uint64
	Download *uint64
	Total    *uint64
	Expire   *time.Time
	reported bool
}

func ParseUserInfo(header string) (UserInfo, error) {
	var result UserInfo
	if strings.TrimSpace(header) == "" {
		return result, nil
	}
	for _, item := range strings.FieldsFunc(header, func(r rune) bool { return r == ';' || r == ',' }) {
		parts := strings.SplitN(strings.TrimSpace(item), "=", 2)
		if len(parts) != 2 {
			continue
		}
		key, value := strings.ToLower(strings.TrimSpace(parts[0])), strings.TrimSpace(parts[1])
		// Providers can attach arbitrary extension fields. Only standard numeric
		// fields participate in accounting.
		switch key {
		case "upload", "download", "total", "expire":
		default:
			continue
		}
		// Traffic-only plans commonly emit "expire=" (or null). Expiration
		// is optional and must not invalidate otherwise complete counters.
		if key == "expire" && (value == "" || strings.EqualFold(value, "null")) {
			result.reported = true
			result.Expire = nil
			continue
		}
		n, err := strconv.ParseUint(value, 10, 63)
		if err != nil {
			return result, fmt.Errorf("invalid subscription-userinfo %s: %w", key, err)
		}
		result.reported = true
		switch key {
		case "upload":
			result.Upload = &n
		case "download":
			result.Download = &n
		case "total":
			result.Total = &n
		case "expire":
			// Zero denotes no expiry. Reject dates that cannot be encoded in JSON.
			if n == 0 {
				result.Expire = nil
				continue
			}
			if n > 253402300799 {
				return result, fmt.Errorf("invalid subscription-userinfo expiry")
			}
			t := time.Unix(int64(n), 0).UTC()
			result.Expire = &t
		}
	}
	return result, nil
}

func (u UserInfo) HasStats() bool {
	return u.reported || u.Upload != nil || u.Download != nil || u.Total != nil || u.Expire != nil
}

func (u UserInfo) Remaining() *uint64 {
	if u.Total == nil || u.Upload == nil || u.Download == nil {
		return nil
	}
	used := *u.Upload
	if ^uint64(0)-used < *u.Download {
		zero := uint64(0)
		return &zero
	}
	used += *u.Download
	if used >= *u.Total {
		zero := uint64(0)
		return &zero
	}
	remaining := *u.Total - used
	return &remaining
}
