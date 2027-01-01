//go:build windows

package cli

import "os"

func termSignal() os.Signal { return os.Interrupt }
