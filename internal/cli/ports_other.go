//go:build !windows

package cli

import "syscall"

var errAddrInUse error = syscall.EADDRINUSE
