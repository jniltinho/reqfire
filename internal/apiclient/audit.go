package apiclient

import (
	"net/url"
	"strings"
)

// AuditTarget is what the audit records of a destination: scheme, host and path, never the query, the fragment or
// user information. typedPath, when set, replaces the path (the path as typed, with {{variables}} unexpanded, so a
// secret placed in the path never reaches the audit).
func AuditTarget(raw, typedPath string) string {
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" {
		// keep only what precedes a query of an unparsable URL
		raw, _, _ = strings.Cut(raw, "?")
		return clipTarget(raw)
	}
	path := u.EscapedPath()
	if typedPath != "" {
		path = typedPath
	}
	return clipTarget(u.Scheme + "://" + u.Host + path)
}

func clipTarget(s string) string {
	if len(s) > 300 {
		return s[:300]
	}
	return s
}
