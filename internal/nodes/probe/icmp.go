package probe

import (
	"context"
	"errors"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
	"time"
)

var replyMilliseconds = regexp.MustCompile(`[=<]\s*([0-9]+(?:[.,][0-9]+)?)\s*ms\b`)

func (e *Engine) ping(ctx context.Context, host string, timeout time.Duration) (float64, error) {
	if e.pingPath == "" {
		return 0, unsupportedError{"服务器未安装系统 ping 工具"}
	}
	measureCtx, cancel := context.WithTimeout(ctx, timeout+time.Second)
	defer cancel()
	cmd := exec.CommandContext(measureCtx, e.pingPath, pingArguments(host, timeout)...)
	hideCommandWindow(cmd)
	configurePingLocale(cmd)
	output, err := cmd.Output()
	if measureCtx.Err() != nil {
		return 0, measureCtx.Err()
	}
	if err != nil {
		var exit *exec.ExitError
		if errors.As(err, &exit) {
			text := strings.ToLower(string(exit.Stderr))
			if strings.Contains(text, "permission") || strings.Contains(text, "not permitted") {
				return 0, unsupportedError{"服务器缺少发送 ICMP 的权限"}
			}
		}
		return 0, safeError("未收到 ICMP 响应；节点可能禁用了 Ping")
	}
	return parsePingReply(output)
}

func parsePingReply(output []byte) (float64, error) {
	for _, line := range strings.Split(string(output), "\n") {
		// A successful echo line contains an address followed by a colon and
		// exactly one millisecond value. This also works with GBK Windows output
		// because neither the localized label nor the localized summary is used.
		if !strings.Contains(line, ":") {
			continue
		}
		matches := replyMilliseconds.FindAllStringSubmatch(line, -1)
		if len(matches) != 1 {
			continue
		}
		ms, err := strconv.ParseFloat(strings.ReplaceAll(matches[0][1], ",", "."), 64)
		if err == nil {
			return ms, nil
		}
	}
	return 0, safeError("系统 Ping 已完成，但无法读取响应延迟")
}
