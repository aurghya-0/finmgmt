//go:build !windows

package cli

import (
	"os"
	"syscall"
)

func termSignal() os.Signal { return syscall.SIGTERM }
