//go:build !windows

package probe

import "os"

func secureProbeDirectory(path string) error { return os.Chmod(path, 0700) }
