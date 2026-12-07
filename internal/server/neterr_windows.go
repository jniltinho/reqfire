package server

import "syscall"

// Why a listener could not be bound, as Winsock reports it (WSAEADDRINUSE, WSAEADDRNOTAVAIL, WSAEACCES): Go does not
// map these to the POSIX names.
var errInUse, errNoAddress, errNotPermitted error = syscall.Errno(10048), syscall.Errno(10049), syscall.Errno(10013)
