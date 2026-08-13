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
}

func ParseUserInfo(header string) (UserInfo, error) {
	var result UserInfo
	if strings.TrimSpace(header) == "" {
		return result, nil
	}
	for _, item := range strings.Split(header, ";") {
		parts := strings.SplitN(strings.TrimSpace(item), "=", 2)
		if len(parts) != 2 {
			continue
		}
		key, value := strings.ToLower(strings.TrimSpace(parts[0])), strings.TrimSpace(parts[1])
		n, err := strconv.ParseUint(value, 10, 64)
		if err != nil {
			return result, fmt.Errorf("invalid subscription-userinfo %s: %w", key, err)
		}
		switch key {
		case "upload":
			result.Upload = &n
		case "download":
			result.Download = &n
		case "total":
			result.Total = &n
		case "expire":
			t := time.Unix(int64(n), 0).UTC()
			result.Expire = &t
		}
	}
	return result, nil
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
