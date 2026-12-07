package convert

import (
	"fmt"
	"strings"
)

// shellWords splits a command line the way a POSIX shell would for quoting: single and double quotes, backslash
// escapes, line continuations ("\" at the end of a line) and $'…' strings. Nothing is expanded.
func shellWords(s string) ([]string, error) {
	var out []string
	var cur strings.Builder
	has := false
	i := 0
	for i < len(s) {
		c := s[i]
		switch {
		case c == '\\' && i+1 < len(s) && (s[i+1] == '\n' || s[i+1] == '\r'):
			i += 2
			if i < len(s) && s[i-1] == '\r' && s[i] == '\n' {
				i++
			}
			continue
		case c == '\\' && i+1 < len(s):
			cur.WriteByte(s[i+1])
			has = true
			i += 2
			continue
		case c == '\'':
			j := strings.IndexByte(s[i+1:], '\'')
			if j < 0 {
				return nil, fmt.Errorf("a single quote is not closed")
			}
			cur.WriteString(s[i+1 : i+1+j])
			has = true
			i += j + 2
			continue
		case c == '$' && i+1 < len(s) && s[i+1] == '\'':
			i += 2
			for i < len(s) && s[i] != '\'' {
				if s[i] == '\\' && i+1 < len(s) {
					switch s[i+1] {
					case 'n':
						cur.WriteByte('\n')
					case 't':
						cur.WriteByte('\t')
					case 'r':
						cur.WriteByte('\r')
					default:
						cur.WriteByte(s[i+1])
					}
					i += 2
					continue
				}
				cur.WriteByte(s[i])
				i++
			}
			i++
			has = true
			continue
		case c == '"':
			i++
			for i < len(s) && s[i] != '"' {
				if s[i] == '\\' && i+1 < len(s) && strings.IndexByte("\"\\$`\n", s[i+1]) >= 0 {
					if s[i+1] != '\n' {
						cur.WriteByte(s[i+1])
					}
					i += 2
					continue
				}
				cur.WriteByte(s[i])
				i++
			}
			if i >= len(s) {
				return nil, fmt.Errorf("a double quote is not closed")
			}
			i++
			has = true
			continue
		case c == ' ' || c == '\t' || c == '\n' || c == '\r':
			if has {
				out = append(out, cur.String())
				cur.Reset()
				has = false
			}
			i++
			continue
		}
		cur.WriteByte(c)
		has = true
		i++
	}
	if has {
		out = append(out, cur.String())
	}
	return out, nil
}

// splitCommands cuts a pasted text into commands: each starts with "curl" or "http"/"https" at the start of a line
// (continued lines belong to the command above).
func splitCommands(text string) []string {
	var cmds []string
	var cur strings.Builder
	lines := strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n")
	cont := false
	for _, l := range lines {
		tl := strings.TrimSpace(l)
		low := strings.ToLower(tl)
		starts := strings.HasPrefix(low, "curl ") || strings.HasPrefix(low, "http ") || strings.HasPrefix(low, "https ") ||
			strings.HasPrefix(low, "xh ") || strings.HasPrefix(low, "$ curl ") || strings.HasPrefix(low, "$ http ")
		if starts && !cont {
			if cur.Len() > 0 {
				cmds = append(cmds, cur.String())
				cur.Reset()
			}
			tl = strings.TrimPrefix(tl, "$ ")
		}
		if tl == "" && !cont {
			continue
		}
		cur.WriteString(tl)
		cur.WriteByte('\n')
		cont = strings.HasSuffix(tl, "\\")
	}
	if strings.TrimSpace(cur.String()) != "" {
		cmds = append(cmds, cur.String())
	}
	return cmds
}
