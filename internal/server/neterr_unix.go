//go:build !windows

package server

import "syscall"

// Why a listener could not be bound, as this system reports it.
var errInUse, errNoAddress, errNotPermitted error = syscall.EADDRINUSE, syscall.EADDRNOTAVAIL, syscall.EACCES
