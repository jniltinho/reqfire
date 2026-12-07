// Package convert turns other tools' files into API client collections and environments, and back: cURL and HTTPie
// commands, Postman v2.1, OpenAPI 3.0/3.1 and Hoppscotch. Imported files are untrusted: they are size-capped, scripts
// are dropped (never run) and only internal $ref are followed.
package convert

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/jniltinho/reqfire/internal/apiclient"
)

// MaxImport is the largest file an import reads.
const MaxImport = 10 << 20

// Formats an import understands.
const (
	FormatAuto       = ""
	FormatCurl       = "curl"
	FormatHTTPie     = "httpie"
	FormatPostman    = "postman"
	FormatOpenAPI    = "openapi"
	FormatHoppscotch = "hoppscotch"
)

// Item is an imported collection, folder or request.
type Item struct {
	Kind        string           `json:"kind"` // collection | folder | rest | graphql
	Name        string           `json:"name"`
	Description string           `json:"description,omitempty"`
	Request     *apiclient.Draft `json:"request,omitempty"`
	Auth        *apiclient.Auth  `json:"auth,omitempty"`
	Headers     []apiclient.KV   `json:"headers,omitempty"`
	Children    []*Item          `json:"children,omitempty"`
}

// Env is an imported environment.
type Env struct {
	Name string `json:"name"`
	Vars []Var  `json:"variables"`
}

// Var is one imported variable.
type Var struct {
	Name   string `json:"name"`
	Value  string `json:"value"`
	Secret bool   `json:"secret"`
}

// Result is what an import found: at most one collection, environments, and what was skipped or changed.
type Result struct {
	Format     string   `json:"format"`
	Collection *Item    `json:"collection,omitempty"`
	Envs       []Env    `json:"environments,omitempty"`
	Report     []string `json:"report"`
}

func (r *Result) note(format string, a ...any) {
	r.Report = append(r.Report, fmt.Sprintf(format, a...))
}

// Requests counts the requests under an item.
func (it *Item) Requests() int {
	if it == nil {
		return 0
	}
	if it.Kind == "rest" || it.Kind == "graphql" {
		return 1
	}
	n := 0
	for _, c := range it.Children {
		n += c.Requests()
	}
	return n
}

// Detect guesses the format of a file or a pasted text.
func Detect(b []byte) string {
	t := bytes.TrimSpace(b)
	low := strings.ToLower(string(t[:min(len(t), 4096)]))
	switch {
	case strings.HasPrefix(low, "curl ") || strings.HasPrefix(low, "curl\t"):
		return FormatCurl
	case strings.HasPrefix(low, "http ") || strings.HasPrefix(low, "https ") || strings.HasPrefix(low, "xh "):
		return FormatHTTPie
	case strings.Contains(low, "schema.getpostman.com") || strings.Contains(low, `"_postman_variable_scope"`):
		return FormatPostman
	case strings.Contains(low, `"openapi"`) || strings.HasPrefix(low, "openapi:") || strings.Contains(low, "\nopenapi:"):
		return FormatOpenAPI
	}
	if len(t) > 0 && (t[0] == '{' || t[0] == '[') {
		var probe any
		if json.Unmarshal(t, &probe) == nil && looksHoppscotch(probe) {
			return FormatHoppscotch
		}
	}
	return ""
}

func looksHoppscotch(v any) bool {
	switch x := v.(type) {
	case []any:
		return len(x) > 0 && looksHoppscotch(x[0])
	case map[string]any:
		_, f := x["folders"]
		_, r := x["requests"]
		_, vars := x["variables"]
		_, n := x["name"]
		return (f && r) || (n && vars && x["values"] == nil)
	}
	return false
}

// Import reads a file or pasted text in the given format (or the detected one).
func Import(format string, b []byte) (*Result, error) {
	if len(b) > MaxImport {
		return nil, fmt.Errorf("the file is larger than %d MiB", MaxImport>>20)
	}
	if format == FormatAuto {
		format = Detect(b)
		if format == "" {
			return nil, fmt.Errorf("unknown format: paste cURL or HTTPie commands, or a Postman, OpenAPI or Hoppscotch file")
		}
	}
	var res *Result
	var err error
	switch format {
	case FormatCurl:
		res, err = importCommands(b, FormatCurl)
	case FormatHTTPie:
		res, err = importCommands(b, FormatHTTPie)
	case FormatPostman:
		res, err = importPostman(b)
	case FormatOpenAPI:
		res, err = importOpenAPI(b)
	case FormatHoppscotch:
		res, err = importHoppscotch(b)
	default:
		return nil, fmt.Errorf("%q is not an import format (curl, httpie, postman, openapi, hoppscotch)", format)
	}
	if err != nil {
		return nil, err
	}
	res.Format = format
	if res.Report == nil {
		res.Report = []string{}
	}
	return res, nil
}

// requestName is a short name for a request with none: method and path.
func requestName(method, url string) string {
	u := url
	if i := strings.Index(u, "://"); i >= 0 {
		u = u[i+3:]
	}
	if i := strings.Index(u, "/"); i >= 0 {
		u = u[i:]
	} else {
		u = "/"
	}
	if i := strings.IndexAny(u, "?#"); i >= 0 {
		u = u[:i]
	}
	n := strings.ToUpper(method) + " " + u
	if len(n) > 120 {
		n = n[:120]
	}
	return n
}

// bodyFor picks the body type of a raw text from its content type (or its look).
func bodyFor(raw, ctype string) apiclient.Body {
	ct := strings.ToLower(ctype)
	switch {
	case raw == "":
		return apiclient.Body{Type: apiclient.BodyNone}
	case strings.Contains(ct, "json"):
		return apiclient.Body{Type: apiclient.BodyJSON, Raw: raw}
	case strings.Contains(ct, "xml"):
		return apiclient.Body{Type: apiclient.BodyXML, Raw: raw}
	case ct == "" && json.Valid([]byte(raw)):
		return apiclient.Body{Type: apiclient.BodyJSON, Raw: raw}
	}
	return apiclient.Body{Type: apiclient.BodyText, Raw: raw}
}
