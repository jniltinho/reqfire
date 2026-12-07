package logs

import (
	"regexp"
	"strings"
)

// Normalize turns the plain way people write log filters into the Kibana (Lucene) search syntax:
//
//	provider_display = Fake Provider   ->  provider_display:"Fake Provider"
//	operation:REFUND,CANCEL                    ->  operation:(REFUND OR CANCEL)
//	operation:CHECKOUT; partner:ACME    ->  (operation:CHECKOUT) AND (partner:ACME)
//
// ";" separates filters (all must match). A filter that is one field and a plain value ("=" or ":") is rewritten:
// "," separates the values (any may match) and a value with spaces or symbols is quoted. Anything that already uses
// the search syntax (quotes, parentheses, brackets, AND/OR/NOT, wildcards in a phrase) is kept as written, so
// Normalize is safe to run on a filter that is already valid, and running it twice changes nothing.
func Normalize(q string) string {
	var parts []string
	for _, c := range splitTop(q, ';') {
		if c = strings.TrimSpace(c); c != "" {
			parts = append(parts, clause(c))
		}
	}
	if len(parts) == 1 {
		return parts[0]
	}
	for i, p := range parts {
		parts[i] = "(" + p + ")"
	}
	return strings.Join(parts, " AND ")
}

var (
	simple = regexp.MustCompile(`^([A-Za-z_@][\w.@-]*)\s*(=|:)\s*(.*)$`)
	// already search syntax: quotes, groups, operators, another field:, or a range such as >10
	syntax   = regexp.MustCompile(`["()\[\]{}]|(^|\s)(AND|OR|NOT|&&|\|\|)(\s|$)|(^|\s)[A-Za-z_@][\w.@-]*:|^[<>]`)
	needsQts = regexp.MustCompile(`[\s+!^~:\\/&|=]`)
)

// clause rewrites one "field = value[, value…]" filter; anything else is returned as written.
func clause(c string) string {
	m := simple.FindStringSubmatch(c)
	if m == nil || syntax.MatchString(m[3]) {
		return c
	}
	field, val := m[1], strings.TrimSpace(m[3])
	if val == "" {
		return c
	}
	var vals []string
	for _, v := range strings.Split(val, ",") {
		if v = strings.TrimSpace(v); v != "" {
			vals = append(vals, term(v))
		}
	}
	if len(vals) == 0 {
		return c
	}
	if len(vals) == 1 {
		return field + ":" + vals[0]
	}
	return field + ":(" + strings.Join(vals, " OR ") + ")"
}

// term quotes a value that the search syntax would split or misread; a single word (wildcards included) stays bare.
func term(v string) string {
	if !needsQts.MatchString(v) {
		return v
	}
	return `"` + strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace(v) + `"`
}

// splitTop splits s on sep where it is not inside quotes, parentheses, brackets or braces.
func splitTop(s string, sep rune) []string {
	var out []string
	depth, quoted, esc, start := 0, false, false, 0
	for i, r := range s {
		switch {
		case esc:
			esc = false
		case r == '\\':
			esc = true
		case r == '"':
			quoted = !quoted
		case quoted:
		case r == '(' || r == '[' || r == '{':
			depth++
		case r == ')' || r == ']' || r == '}':
			if depth > 0 {
				depth--
			}
		case r == sep && depth == 0:
			out = append(out, s[start:i])
			start = i + 1
		}
	}
	return append(out, s[start:])
}
