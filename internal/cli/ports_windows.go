package cli

import "syscall"

// errAddrInUse is Winsock's WSAEADDRINUSE, which syscall doesn't name.
var errAddrInUse error = syscall.Errno(10048)
