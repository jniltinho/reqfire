package convert

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/jniltinho/reqfire/internal/apiclient"
)

type pmKV struct {
	Key      string `json:"key"`
	Value    any    `json:"value"`
	Disabled bool   `json:"disabled,omitempty"`
	Type     string `json:"type,omitempty"`
	Src      any    `json:"src,omitempty"`
	Enabled  *bool  `json:"enabled,omitempty"`
}

func (k pmKV) str() string {
	switch v := k.Value.(type) {
	case string:
		return v
	case nil:
		return ""
	default:
		b, _ := json.Marshal(v)
		return string(b)
	}
}

type pmAuth struct {
	Type   string `json:"type"`
	Bearer []pmKV `json:"bearer,omitempty"`
	Basic  []pmKV `json:"basic,omitempty"`
	APIKey []pmKV `json:"apikey,omitempty"`
}

type pmBody struct {
	Mode       string `json:"mode"`
	Raw        string `json:"raw,omitempty"`
	URLEncoded []pmKV `json:"urlencoded,omitempty"`
	FormData   []pmKV `json:"formdata,omitempty"`
	GraphQL    *struct {
		Query     string `json:"query"`
		Variables string `json:"variables"`
	} `json:"graphql,omitempty"`
	Options *struct {
		Raw struct {
			Language string `json:"language"`
		} `json:"raw"`
	} `json:"options,omitempty"`
}

type pmRequest struct {
	Method      string          `json:"method"`
	Header      []pmKV          `json:"header"`
	URL         json.RawMessage `json:"url"`
	Body        *pmBody         `json:"body,omitempty"`
	Auth        *pmAuth         `json:"auth,omitempty"`
	Description any             `json:"description,omitempty"`
}

type pmEvent struct {
	Listen string `json:"listen"`
	Script struct {
		Exec any `json:"exec"`
	} `json:"script"`
}

type pmItem struct {
	Name        string          `json:"name"`
	Description any             `json:"description,omitempty"`
	Item        []pmItem        `json:"item,omitempty"`
	Request     json.RawMessage `json:"request,omitempty"`
	Auth        *pmAuth         `json:"auth,omitempty"`
	Event       []pmEvent       `json:"event,omitempty"`
}

type pmCollection struct {
	Info struct {
		Name        string `json:"name"`
		Description any    `json:"description,omitempty"`
		Schema      string `json:"schema"`
	} `json:"info"`
	Item     []pmItem  `json:"item"`
	Auth     *pmAuth   `json:"auth,omitempty"`
	Event    []pmEvent `json:"event,omitempty"`
	Variable []pmKV    `json:"variable,omitempty"`
}

type pmEnv struct {
	Name   string `json:"name"`
	Values []pmKV `json:"values"`
	Scope  string `json:"_postman_variable_scope"`
}

func descText(v any) string {
	switch x := v.(type) {
	case string:
		return x
	case map[string]any:
		if s, ok := x["content"].(string); ok {
			return s
		}
	}
	return ""
}

func hasScript(evs []pmEvent) bool {
	for _, e := range evs {
		switch x := e.Script.Exec.(type) {
		case []any:
			for _, l := range x {
				if s, _ := l.(string); strings.TrimSpace(s) != "" {
					return true
				}
			}
		case string:
			if strings.TrimSpace(x) != "" {
				return true
			}
		}
	}
	return false
}

func pmFind(kv []pmKV, key string) string {
	for _, k := range kv {
		if k.Key == key {
			return k.str()
		}
	}
	return ""
}

func fromPMAuth(a *pmAuth, res *Result, where string) *apiclient.Auth {
	if a == nil {
		return nil
	}
	switch a.Type {
	case "noauth":
		return &apiclient.Auth{Type: apiclient.AuthNone}
	case "bearer":
		return &apiclient.Auth{Type: apiclient.AuthBearer, Token: pmFind(a.Bearer, "token")}
	case "basic":
		return &apiclient.Auth{Type: apiclient.AuthBasic, User: pmFind(a.Basic, "username"), Password: pmFind(a.Basic, "password")}
	case "apikey":
		in := "header"
		if pmFind(a.APIKey, "in") == "query" {
			in = "query"
		}
		return &apiclient.Auth{Type: apiclient.AuthAPIKey, Key: pmFind(a.APIKey, "key"), Value: pmFind(a.APIKey, "value"), In: in}
	case "":
		return nil
	}
	res.note("%s: the %s authorization is not supported and was left out", where, a.Type)
	return &apiclient.Auth{Type: apiclient.AuthNone}
}

func pmURL(raw json.RawMessage) string {
	var s string
	if json.Unmarshal(raw, &s) == nil {
		return s
	}
	var u struct {
		Raw string `json:"raw"`
	}
	_ = json.Unmarshal(raw, &u)
	return u.Raw
}

func importPostman(b []byte) (*Result, error) {
	res := &Result{}
	var probe map[string]any
	if err := json.Unmarshal(b, &probe); err != nil {
		return nil, fmt.Errorf("not a Postman JSON file: %v", err)
	}
	if _, ok := probe["values"]; ok {
		var e pmEnv
		_ = json.Unmarshal(b, &e)
		res.Envs = append(res.Envs, pmEnvToEnv(e))
		return res, nil
	}
	var c pmCollection
	if err := json.Unmarshal(b, &c); err != nil {
		return nil, fmt.Errorf("not a Postman collection: %v", err)
	}
	if c.Info.Schema != "" && !strings.Contains(c.Info.Schema, "v2.1") && !strings.Contains(c.Info.Schema, "v2.0") {
		res.note("the collection schema %s is not v2.1: it was read as v2.1", c.Info.Schema)
	}
	coll := &Item{Kind: "collection", Name: orName(c.Info.Name, "Postman collection"), Description: descText(c.Info.Description)}
	coll.Auth = fromPMAuth(c.Auth, res, coll.Name)
	if hasScript(c.Event) {
		res.note("%s: the collection's scripts were skipped (scripts are never run)", coll.Name)
	}
	coll.Children = pmItems(c.Item, res)
	res.Collection = coll
	if len(c.Variable) > 0 {
		e := Env{Name: coll.Name + " variables"}
		for _, v := range c.Variable {
			e.Vars = append(e.Vars, Var{Name: v.Key, Value: v.str()})
		}
		res.Envs = append(res.Envs, e)
		res.note("the collection variables became the environment %q", e.Name)
	}
	return res, nil
}

func orName(n, def string) string {
	if strings.TrimSpace(n) == "" {
		return def
	}
	return strings.TrimSpace(n)
}

func pmItems(items []pmItem, res *Result) []*Item {
	var out []*Item
	for _, it := range items {
		if it.Request == nil {
			f := &Item{Kind: "folder", Name: orName(it.Name, "Folder"), Description: descText(it.Description)}
			f.Auth = fromPMAuth(it.Auth, res, f.Name)
			if hasScript(it.Event) {
				res.note("%s: the folder's scripts were skipped (scripts are never run)", f.Name)
			}
			f.Children = pmItems(it.Item, res)
			out = append(out, f)
			continue
		}
		var r pmRequest
		var s string
		if json.Unmarshal(it.Request, &s) == nil {
			r = pmRequest{Method: "GET", URL: it.Request}
		} else if err := json.Unmarshal(it.Request, &r); err != nil {
			res.note("%s skipped: %v", it.Name, err)
			continue
		}
		name := orName(it.Name, "Request")
		d := apiclient.Draft{Kind: "rest", Method: strings.ToUpper(orName(r.Method, "GET")), URL: pmURL(r.URL), Follow: true,
			Auth: apiclient.Auth{Type: apiclient.AuthInherit}, Body: apiclient.Body{Type: apiclient.BodyNone}}
		d.Params = paramsOf(d.URL)
		for _, h := range r.Header {
			d.Headers = append(d.Headers, apiclient.KV{Name: h.Key, Value: h.str(), Disabled: h.Disabled})
		}
		if a := fromPMAuth(r.Auth, res, name); a != nil {
			d.Auth = *a
		}
		if b := r.Body; b != nil {
			switch b.Mode {
			case "raw":
				ct := headerValue(d.Headers, "Content-Type")
				if ct == "" && b.Options != nil {
					ct = b.Options.Raw.Language
				}
				d.Body = bodyFor(b.Raw, ct)
			case "urlencoded":
				d.Body = apiclient.Body{Type: apiclient.BodyForm}
				for _, f := range b.URLEncoded {
					d.Body.Fields = append(d.Body.Fields, apiclient.KV{Name: f.Key, Value: f.str(), Disabled: f.Disabled})
				}
			case "formdata":
				d.Body = apiclient.Body{Type: apiclient.BodyMultipart}
				for _, f := range b.FormData {
					kv := apiclient.KV{Name: f.Key, Value: f.str(), Disabled: f.Disabled}
					if f.Type == "file" {
						src, _ := f.Src.(string)
						kv.File, kv.Value = orName(src, f.Key), ""
						res.note("%s: the file of the field %s was not imported (attach it again)", name, f.Key)
					}
					d.Body.Fields = append(d.Body.Fields, kv)
				}
			case "graphql":
				if b.GraphQL != nil {
					d.Kind = "graphql"
					d.GraphQL = &apiclient.GraphQL{Query: b.GraphQL.Query, Variables: b.GraphQL.Variables}
				}
			case "file":
				res.note("%s: the binary file body was not imported", name)
			}
		}
		if hasScript(it.Event) {
			res.note("%s: the script was skipped (scripts are never run)", name)
		}
		kind := "rest"
		if d.Kind == "graphql" {
			kind = "graphql"
		}
		out = append(out, &Item{Kind: kind, Name: name, Description: descText(r.Description), Request: &d})
	}
	return out
}

func pmEnvToEnv(e pmEnv) Env {
	out := Env{Name: orName(e.Name, "Postman environment")}
	for _, v := range e.Values {
		if v.Enabled != nil && !*v.Enabled {
			continue
		}
		out.Vars = append(out.Vars, Var{Name: v.Key, Value: v.str(), Secret: v.Type == "secret"})
	}
	return out
}

// ExportPostman writes a collection as a Postman v2.1 file. Secret values are never in it: a stored or typed secret
// is left empty, the authorization type kept.
func ExportPostman(c *Item) ([]byte, error) {
	var out pmCollection
	out.Info.Name = c.Name
	out.Info.Description = c.Description
	out.Info.Schema = "https://schema.getpostman.com/json/collection/v2.1.0/collection.json"
	out.Auth = toPMAuth(c.Auth)
	out.Item = toPMItems(c.Children, c)
	return json.MarshalIndent(out, "", "  ")
}

func toPMAuth(a *apiclient.Auth) *pmAuth {
	if a == nil {
		return nil
	}
	keep := func(v string) string {
		if strings.Contains(v, "{{") && !a.Stored {
			return v
		}
		return ""
	}
	switch a.Type {
	case apiclient.AuthNone:
		return &pmAuth{Type: "noauth"}
	case apiclient.AuthBearer:
		return &pmAuth{Type: "bearer", Bearer: []pmKV{{Key: "token", Value: keep(a.Token), Type: "string"}}}
	case apiclient.AuthBasic:
		return &pmAuth{Type: "basic", Basic: []pmKV{{Key: "username", Value: a.User, Type: "string"}, {Key: "password", Value: keep(a.Password), Type: "string"}}}
	case apiclient.AuthAPIKey:
		return &pmAuth{Type: "apikey", APIKey: []pmKV{{Key: "key", Value: a.Key, Type: "string"}, {Key: "value", Value: keep(a.Value), Type: "string"},
			{Key: "in", Value: orName(a.In, "header"), Type: "string"}}}
	}
	return nil
}

func secretFree(h apiclient.KV) string {
	if (h.Secret || h.Stored || apiclient.Sensitive(h.Name)) && !(strings.Contains(h.Value, "{{") && !h.Stored) {
		return ""
	}
	return h.Value
}

func toPMItems(items []*Item, _ *Item) []pmItem {
	out := []pmItem{}
	for _, it := range items {
		if it.Kind == "folder" {
			out = append(out, pmItem{Name: it.Name, Description: it.Description, Auth: toPMAuth(it.Auth), Item: toPMItems(it.Children, it)})
			continue
		}
		d := it.Request
		if d == nil {
			continue
		}
		r := pmRequest{Method: orName(d.Method, "GET"), Header: []pmKV{}, Description: it.Description}
		r.URL, _ = json.Marshal(map[string]string{"raw": d.URL})
		for _, h := range d.Headers {
			r.Header = append(r.Header, pmKV{Key: h.Name, Value: secretFree(h), Disabled: h.Disabled})
		}
		if d.Auth.Type != apiclient.AuthInherit && d.Auth.Type != "" {
			r.Auth = toPMAuth(&d.Auth)
		}
		switch {
		case d.Kind == "graphql" && d.GraphQL != nil:
			r.Body = &pmBody{Mode: "graphql", GraphQL: &struct {
				Query     string `json:"query"`
				Variables string `json:"variables"`
			}{d.GraphQL.Query, d.GraphQL.Variables}}
		case d.Body.Type == apiclient.BodyJSON || d.Body.Type == apiclient.BodyText || d.Body.Type == apiclient.BodyXML:
			r.Body = &pmBody{Mode: "raw", Raw: d.Body.Raw}
			lang := map[string]string{apiclient.BodyJSON: "json", apiclient.BodyXML: "xml", apiclient.BodyText: "text"}[d.Body.Type]
			r.Body.Options = &struct {
				Raw struct {
					Language string `json:"language"`
				} `json:"raw"`
			}{}
			r.Body.Options.Raw.Language = lang
		case d.Body.Type == apiclient.BodyForm:
			r.Body = &pmBody{Mode: "urlencoded"}
			for _, f := range d.Body.Fields {
				r.Body.URLEncoded = append(r.Body.URLEncoded, pmKV{Key: f.Name, Value: secretFree(f), Disabled: f.Disabled})
			}
		case d.Body.Type == apiclient.BodyMultipart:
			r.Body = &pmBody{Mode: "formdata"}
			for _, f := range d.Body.Fields {
				if f.File != "" {
					r.Body.FormData = append(r.Body.FormData, pmKV{Key: f.Name, Type: "file", Src: f.File, Disabled: f.Disabled})
				} else {
					r.Body.FormData = append(r.Body.FormData, pmKV{Key: f.Name, Value: secretFree(f), Type: "text", Disabled: f.Disabled})
				}
			}
		}
		raw, _ := json.Marshal(r)
		out = append(out, pmItem{Name: it.Name, Request: raw})
	}
	return out
}

// ExportPostmanEnv writes an environment as a Postman environment file; secret values are left empty.
func ExportPostmanEnv(e Env) ([]byte, error) {
	out := pmEnv{Name: e.Name, Scope: "environment", Values: []pmKV{}}
	t := true
	for _, v := range e.Vars {
		val, typ := v.Value, "default"
		if v.Secret {
			val, typ = "", "secret"
		}
		out.Values = append(out.Values, pmKV{Key: v.Name, Value: val, Type: typ, Enabled: &t})
	}
	return json.MarshalIndent(out, "", "  ")
}
