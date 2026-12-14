//go:build !windows

package probe

import (
	"os"
	"os/exec"
	"time"
)

func hideCommandWindow(cmd *exec.Cmd)   {}
func configurePingLocale(cmd *exec.Cmd) { cmd.Env = append(os.Environ(), "LC_ALL=C", "LANG=C") }
func pingArguments(host string, timeout time.Duration) []string {
	// The context is the portable timeout. -W uses different units on BSD and
	// Linux; -c/-n are supported by their system ping implementations.
	return []string{"-n", "-c", "1", host}
}
