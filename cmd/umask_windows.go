//go:build windows

package cmd

// restrictUmask does nothing on Windows: the data directory inherits the profile's ACLs.
func restrictUmask() {}
