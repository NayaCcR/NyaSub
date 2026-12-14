//go:build windows

package probe

import (
	"os/exec"
	"strconv"
	"syscall"
	"time"
)

func hideCommandWindow(cmd *exec.Cmd)   { cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true} }
func configurePingLocale(cmd *exec.Cmd) {}
func pingArguments(host string, timeout time.Duration) []string {
	return []string{"-n", "1", "-w", strconv.FormatInt(timeout.Milliseconds(), 10), host}
}
