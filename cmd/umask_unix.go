//go:build !windows

package cmd

import "syscall"

// restrictUmask keeps the database and its key for this account only.
func restrictUmask() { syscall.Umask(0o077) }
