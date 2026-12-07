package convert

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/jniltinho/reqfire/internal/apiclient"
)

// Hoppscotch's collection export: folders and requests; its variables use <<name>> (older) or {{name}}.
type hsKV struct {
	Key    string `json:"key"`
	Value  string `json:"value"`
	Active *bool  `json:"active,omitempty"`
}

type hsAuth struct {
	AuthType   string `json:"authType"`
	AuthActive bool   `json:"authActive"`
	Token      string `json:"token,omitempty"`
	Username   string `json:"username,omitempty"`
	Password   string `json:"password,omitempty"`
	Key        string `json:"key,omitempty"`
	Value      string `json:"value,omitempty"`
	AddTo      string `json:"addTo,omitempty"`
}

type hsBody struct {
	ContentType *string         `json:"contentType"`
	Body        json.RawMessage `json:"body"`
}

type hsRequest struct {
	V                string  `json:"v,omitempty"`
	Name             string  `json:"name"`
	Method           string  `json:"method"`
	Endpoint         string  `json:"endpoint"`
	URL              string  `json:"url,omitempty"` // GraphQL requests
	Headers          []hsKV  `json:"headers"`
	Params           []hsKV  `json:"params"`
	Body             *hsBody `json:"body,omitempty"`
	Auth             *hsAuth `json:"auth,omitempty"`
	PreRequestScript string  `json:"preRequestScript,omitempty"`
	TestScript       string  `json:"testScript,omitempty"`
	Query            string  `json:"query,omitempty"`
	Variables        string  `json:"variables,omitempty"`
}

type hsCollection struct {
	V        any            `json:"v,omitempty"`
	Name     string         `json:"name"`
	Folders  []hsCollection `json:"folders"`
	Requests []hsRequest    `json:"requests"`
	Auth     *hsAuth        `json:"auth,omitempty"`
	Headers  []hsKV         `json:"headers,omitempty"`
}

type hsEnv struct {
	Name      string `json:"name"`
	Variables []struct {
		Key    string `json:"key"`
		Value  string `json:"value"`
		Secret bool   `json:"secret"`
	} `json:"variables"`
}

func hsVars(s string) string { return strings.NewReplacer("<<", "{{", ">>", "}}").Replace(s) }

func importHoppscotch(b []byte) (*Result, error) {
	res := &Result{}
	var arr []json.RawMessage
	if json.Unmarshal(b, &arr) != nil {
		arr = []json.RawMessage{b}
	}
	var colls []*Item
	for _, raw := range arr {
		var probe map[string]any
		_ = json.Unmarshal(raw, &probe)
		if _, ok := probe["requests"]; !ok {
			if _, ok := probe["variables"]; ok {
				var e hsEnv
				_ = json.Unmarshal(raw, &e)
				env := Env{Name: orName(e.Name, "Hoppscotch environment")}
				for _, v := range e.Variables {
					env.Vars = append(env.Vars, Var{Name: v.Key, Value: v.Value, Secret: v.Secret})
				}
				res.Envs = append(res.Envs, env)
				continue
			}
		}
		var c hsCollection
		if err := json.Unmarshal(raw, &c); err != nil {
			return nil, fmt.Errorf("not a Hoppscotch export: %v", err)
		}
		colls = append(colls, hsFolder(c, "collection", res))
	}
	switch len(colls) {
	case 0:
	case 1:
		res.Collection = colls[0]
	default:
		root := &Item{Kind: "collection", Name: "Hoppscotch"}
		for _, c := range colls {
			c.Kind = "folder"
			root.Children = append(root.Children, c)
		}
		res.Collection = root
		res.note("the %d collections of the file became folders of one collection", len(colls))
	}
	if res.Collection == nil && len(res.Envs) == 0 {
		return nil, fmt.Errorf("the file holds no collection or environment")
	}
	return res, nil
}

func hsToAuth(a *hsAuth, res *Result, where string) *apiclient.Auth {
	if a == nil {
		return nil
	}
	if !a.AuthActive && a.AuthType != "inherit" {
		return &apiclient.Auth{Type: apiclient.AuthNone}
	}
	switch a.AuthType {
	case "inherit":
		return &apiclient.Auth{Type: apiclient.AuthInherit}
	case "none", "":
		return &apiclient.Auth{Type: apiclient.AuthNone}
	case "bearer":
		return &apiclient.Auth{Type: apiclient.AuthBearer, Token: hsVars(a.Token)}
	case "basic":
		return &apiclient.Auth{Type: apiclient.AuthBasic, User: hsVars(a.Username), Password: hsVars(a.Password)}
	case "api-key":
		in := "header"
		if strings.EqualFold(a.AddTo, "QUERY_PARAMS") || strings.EqualFold(a.AddTo, "query") {
			in = "query"
		}
		return &apiclient.Auth{Type: apiclient.AuthAPIKey, Key: a.Key, Value: hsVars(a.Value), In: in}
	}
	res.note("%s: the %s authorization is not supported and was left out", where, a.AuthType)
	return &apiclient.Auth{Type: apiclient.AuthNone}
}

func hsFolder(c hsCollection, kind string, res *Result) *Item {
	it := &Item{Kind: kind, Name: orName(c.Name, "Collection")}
	it.Auth = hsToAuth(c.Auth, res, it.Name)
	for _, h := range c.Headers {
		it.Headers = append(it.Headers, apiclient.KV{Name: h.Key, Value: hsVars(h.Value), Disabled: h.Active != nil && !*h.Active})
	}
	for _, f := range c.Folders {
		it.Children = append(it.Children, hsFolder(f, "folder", res))
	}
	for _, r := range c.Requests {
		name := orName(r.Name, "Request")
		d := apiclient.Draft{Kind: "rest", Method: strings.ToUpper(orName(r.Method, "GET")), URL: hsVars(r.Endpoint), Follow: true,
			Auth: apiclient.Auth{Type: apiclient.AuthInherit}, Body: apiclient.Body{Type: apiclient.BodyNone}}
		if r.Query != "" || (r.Endpoint == "" && r.URL != "") {
			d.Kind, d.Method, d.URL = "graphql", "POST", hsVars(r.URL)
			d.GraphQL = &apiclient.GraphQL{Query: r.Query, Variables: r.Variables}
		}
		var q []string
		for _, p := range r.Params {
			if p.Active != nil && !*p.Active {
				continue
			}
			q = append(q, p.Key+"="+hsVars(p.Value))
		}
		if len(q) > 0 {
			sep := "?"
			if strings.Contains(d.URL, "?") {
				sep = "&"
			}
			d.URL += sep + strings.Join(q, "&")
		}
		d.Params = paramsOf(d.URL)
		for _, h := range r.Headers {
			d.Headers = append(d.Headers, apiclient.KV{Name: h.Key, Value: hsVars(h.Value), Disabled: h.Active != nil && !*h.Active})
		}
		if a := hsToAuth(r.Auth, res, name); a != nil {
			d.Auth = *a
		}
		if r.Body != nil && r.Body.ContentType != nil && d.Kind == "rest" {
			ct := *r.Body.ContentType
			var s string
			if json.Unmarshal(r.Body.Body, &s) == nil {
				s = hsVars(s)
				switch {
				case ct == "application/x-www-form-urlencoded":
					d.Body = apiclient.Body{Type: apiclient.BodyForm}
					for _, line := range strings.Split(s, "\n") {
						k, v, ok := strings.Cut(line, ":")
						if ok && strings.TrimSpace(k) != "" {
							d.Body.Fields = append(d.Body.Fields, apiclient.KV{Name: strings.TrimSpace(k), Value: strings.TrimSpace(v)})
						}
					}
				default:
					d.Body = bodyFor(s, ct)
				}
			} else if ct == "multipart/form-data" {
				var fields []struct {
					Key    string `json:"key"`
					Value  any    `json:"value"`
					Active bool   `json:"active"`
					IsFile bool   `json:"isFile"`
				}
				_ = json.Unmarshal(r.Body.Body, &fields)
				d.Body = apiclient.Body{Type: apiclient.BodyMultipart}
				for _, f := range fields {
					kv := apiclient.KV{Name: f.Key, Disabled: !f.Active}
					if f.IsFile {
						kv.File = f.Key
						res.note("%s: the file of the field %s was not imported (attach it again)", name, f.Key)
					} else {
						kv.Value = hsVars(fmt.Sprint(f.Value))
					}
					d.Body.Fields = append(d.Body.Fields, kv)
				}
			}
		}
		if strings.TrimSpace(r.PreRequestScript) != "" || strings.TrimSpace(r.TestScript) != "" {
			res.note("%s: the scripts were skipped (scripts are never run)", name)
		}
		kind := "rest"
		if d.Kind == "graphql" {
			kind = "graphql"
		}
		it.Children = append(it.Children, &Item{Kind: kind, Name: name, Request: &d})
	}
	return it
}

// ExportHoppscotch writes a collection as a Hoppscotch collection export (an array of one collection), secrets left out.
func ExportHoppscotch(c *Item) ([]byte, error) {
	return json.MarshalIndent([]hsCollection{toHS(c)}, "", "  ")
}

func fromAuth(a *apiclient.Auth) *hsAuth {
	if a == nil {
		return &hsAuth{AuthType: "inherit", AuthActive: true}
	}
	keep := func(v string) string {
		if strings.Contains(v, "{{") && !a.Stored {
			return v
		}
		return ""
	}
	switch a.Type {
	case apiclient.AuthBearer:
		return &hsAuth{AuthType: "bearer", AuthActive: true, Token: keep(a.Token)}
	case apiclient.AuthBasic:
		return &hsAuth{AuthType: "basic", AuthActive: true, Username: a.User, Password: keep(a.Password)}
	case apiclient.AuthAPIKey:
		to := "HEADERS"
		if a.In == "query" {
			to = "QUERY_PARAMS"
		}
		return &hsAuth{AuthType: "api-key", AuthActive: true, Key: a.Key, Value: keep(a.Value), AddTo: to}
	case apiclient.AuthNone:
		return &hsAuth{AuthType: "none", AuthActive: true}
	}
	return &hsAuth{AuthType: "inherit", AuthActive: true}
}

func toHS(c *Item) hsCollection {
	out := hsCollection{V: 2, Name: c.Name, Folders: []hsCollection{}, Requests: []hsRequest{}, Auth: fromAuth(c.Auth), Headers: []hsKV{}}
	t := true
	for _, h := range c.Headers {
		out.Headers = append(out.Headers, hsKV{Key: h.Name, Value: secretFree(h), Active: &t})
	}
	for _, it := range c.Children {
		if it.Kind == "folder" {
			out.Folders = append(out.Folders, toHS(it))
			continue
		}
		d := it.Request
		if d == nil {
			continue
		}
		r := hsRequest{V: "1", Name: it.Name, Method: d.Method, Endpoint: d.URL, Headers: []hsKV{}, Params: []hsKV{}, Auth: fromAuth(&d.Auth)}
		for _, h := range d.Headers {
			a := !h.Disabled
			r.Headers = append(r.Headers, hsKV{Key: h.Name, Value: secretFree(h), Active: &a})
		}
		if d.Kind == "graphql" && d.GraphQL != nil {
			r.URL, r.Endpoint, r.Query, r.Variables = d.URL, "", d.GraphQL.Query, d.GraphQL.Variables
		} else {
			ct := map[string]string{apiclient.BodyJSON: "application/json", apiclient.BodyXML: "application/xml", apiclient.BodyText: "text/plain",
				apiclient.BodyForm: "application/x-www-form-urlencoded", apiclient.BodyMultipart: "multipart/form-data"}[d.Body.Type]
			switch d.Body.Type {
			case apiclient.BodyJSON, apiclient.BodyXML, apiclient.BodyText:
				b, _ := json.Marshal(d.Body.Raw)
				r.Body = &hsBody{ContentType: &ct, Body: b}
			case apiclient.BodyForm:
				var lines []string
				for _, f := range d.Body.Fields {
					lines = append(lines, f.Name+": "+secretFree(f))
				}
				b, _ := json.Marshal(strings.Join(lines, "\n"))
				r.Body = &hsBody{ContentType: &ct, Body: b}
			case apiclient.BodyMultipart:
				var fs []map[string]any
				for _, f := range d.Body.Fields {
					fs = append(fs, map[string]any{"key": f.Name, "value": secretFree(f), "active": !f.Disabled, "isFile": f.File != ""})
				}
				b, _ := json.Marshal(fs)
				r.Body = &hsBody{ContentType: &ct, Body: b}
			default:
				r.Body = &hsBody{Body: json.RawMessage("null")}
			}
		}
		out.Requests = append(out.Requests, r)
	}
	return out
}
