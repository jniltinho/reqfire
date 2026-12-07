//go:build !desktop || !(linux || windows)

package desktop

// Available tells why no window can be opened: this build has none.
func Available() error { return ErrNoWindow }

// Run reports that this build has no window.
func Run(Options) error { return ErrNoWindow }

// OpenURL reports that this build has no window.
func OpenURL(string) error { return ErrNoWindow }
