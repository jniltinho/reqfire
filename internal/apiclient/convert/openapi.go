package convert

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"

	"github.com/jniltinho/reqfire/internal/apiclient"
	"go.yaml.in/yaml/v3"
)

// importOpenAPI reads an OpenAPI 3.0/3.1 document (JSON or YAML): one request per operation, in a folder per tag,
// the URL starting with {{base_url}} (servers[0] becomes that variable in a new environment), and an example body
// (or a minimal one built from the schema). Only internal $ref ("#/…") are followed: nothing is fetched.
func importOpenAPI(b []byte) (*Result, error) {
	var doc map[string]any
	if err := yaml.Unmarshal(b, &doc); err != nil {
		return nil, fmt.Errorf("not an OpenAPI document: %v", err)
	}
	doc = normalize(doc).(map[string]any)
	ver, _ := doc["openapi"].(string)
	if !strings.HasPrefix(ver, "3.") {
		if _, ok := doc["swagger"]; ok {
			return nil, fmt.Errorf("Swagger 2.0 is not supported: convert it to OpenAPI 3 first")
		}
		return nil, fmt.Errorf("not an OpenAPI 3 document")
	}
	res := &Result{}
	info, _ := doc["info"].(map[string]any)
	title, _ := info["title"].(string)
	coll := &Item{Kind: "collection", Name: orName(title, "OpenAPI")}
	if d, ok := info["description"].(string); ok {
		coll.Description = d
	}
	o := &oapi{doc: doc, res: res}
	if servers, _ := doc["servers"].([]any); len(servers) > 0 {
		if s, _ := servers[0].(map[string]any); s != nil {
			u, _ := s["url"].(string)
			if vars, _ := s["variables"].(map[string]any); vars != nil {
				for k, v := range vars {
					if vm, _ := v.(map[string]any); vm != nil {
						u = strings.ReplaceAll(u, "{"+k+"}", fmt.Sprint(vm["default"]))
					}
				}
			}
			res.Envs = append(res.Envs, Env{Name: coll.Name, Vars: []Var{{Name: "base_url", Value: strings.TrimSuffix(u, "/")}}})
		}
	}
	if len(res.Envs) == 0 {
		res.note("the document names no server: set base_url in an environment")
	}
	folders := map[string]*Item{}
	var order []string
	paths, _ := doc["paths"].(map[string]any)
	pathKeys := make([]string, 0, len(paths))
	for p := range paths {
		pathKeys = append(pathKeys, p)
	}
	sort.Strings(pathKeys)
	for _, p := range pathKeys {
		pi, _ := o.deref(paths[p]).(map[string]any)
		common, _ := pi["parameters"].([]any)
		for _, m := range []string{"get", "post", "put", "patch", "delete", "head", "options"} {
			op, _ := pi[m].(map[string]any)
			if op == nil {
				continue
			}
			it := o.operation(strings.ToUpper(m), p, op, common)
			tag := ""
			if tags, _ := op["tags"].([]any); len(tags) > 0 {
				tag, _ = tags[0].(string)
			}
			if tag == "" {
				coll.Children = append(coll.Children, it)
				continue
			}
			f, ok := folders[tag]
			if !ok {
				f = &Item{Kind: "folder", Name: tag}
				folders[tag] = f
				order = append(order, tag)
			}
			f.Children = append(f.Children, it)
		}
	}
	var fs []*Item
	for _, t := range order {
		fs = append(fs, folders[t])
	}
	coll.Children = append(fs, coll.Children...)
	if coll.Requests() == 0 {
		return nil, fmt.Errorf("the document has no operation")
	}
	res.Collection = coll
	return res, nil
}

// normalize turns YAML maps into JSON-like ones.
func normalize(v any) any {
	switch x := v.(type) {
	case map[string]any:
		for k, e := range x {
			x[k] = normalize(e)
		}
		return x
	case map[any]any:
		m := map[string]any{}
		for k, e := range x {
			m[fmt.Sprint(k)] = normalize(e)
		}
		return m
	case []any:
		for i := range x {
			x[i] = normalize(x[i])
		}
	}
	return v
}

type oapi struct {
	doc  map[string]any
	res  *Result
	seen map[string]bool
}

// deref follows an internal $ref; a remote one is reported and left out.
func (o *oapi) deref(v any) any {
	for i := 0; i < 16; i++ {
		m, _ := v.(map[string]any)
		ref, _ := m["$ref"].(string)
		if ref == "" {
			return v
		}
		if !strings.HasPrefix(ref, "#/") {
			if o.seen == nil {
				o.seen = map[string]bool{}
			}
			if !o.seen[ref] {
				o.seen[ref] = true
				o.res.note("the remote reference %s was not fetched", ref)
			}
			return nil
		}
		var cur any = o.doc
		for _, part := range strings.Split(ref[2:], "/") {
			part = strings.ReplaceAll(strings.ReplaceAll(part, "~1", "/"), "~0", "~")
			cm, _ := cur.(map[string]any)
			cur = cm[part]
		}
		v = cur
	}
	return nil
}

func (o *oapi) operation(method, path string, op map[string]any, common []any) *Item {
	name, _ := op["summary"].(string)
	if name == "" {
		name, _ = op["operationId"].(string)
	}
	name = orName(name, method+" "+path)
	// path parameters {id} become variables {{id}}
	url := "{{base_url}}" + strings.NewReplacer("{", "{{", "}", "}}").Replace(path)
	d := apiclient.Draft{Kind: "rest", Method: method, URL: url, Follow: true, Auth: apiclient.Auth{Type: apiclient.AuthInherit},
		Body: apiclient.Body{Type: apiclient.BodyNone}}
	params := append(append([]any{}, common...), anySlice(op["parameters"])...)
	var query []string
	for _, p := range params {
		pm, _ := o.deref(p).(map[string]any)
		if pm == nil {
			continue
		}
		pname, _ := pm["name"].(string)
		in, _ := pm["in"].(string)
		req, _ := pm["required"].(bool)
		val := o.exampleOf(pm)
		switch in {
		case "query":
			if req || val != "" {
				query = append(query, pname+"="+val)
			}
		case "header":
			d.Headers = append(d.Headers, apiclient.KV{Name: pname, Value: val, Disabled: !req})
		}
	}
	if len(query) > 0 {
		d.URL += "?" + strings.Join(query, "&")
		d.Params = paramsOf(d.URL)
	}
	if rb, _ := o.deref(op["requestBody"]).(map[string]any); rb != nil {
		content, _ := rb["content"].(map[string]any)
		for _, ct := range []string{"application/json", "application/x-www-form-urlencoded", "multipart/form-data", "application/xml", "text/plain"} {
			mt, ok := content[ct].(map[string]any)
			if !ok {
				continue
			}
			ex := o.bodyExample(mt)
			switch ct {
			case "application/json":
				b, _ := json.MarshalIndent(ex, "", "  ")
				d.Body = apiclient.Body{Type: apiclient.BodyJSON, Raw: string(b)}
			case "application/x-www-form-urlencoded", "multipart/form-data":
				typ := apiclient.BodyForm
				if ct == "multipart/form-data" {
					typ = apiclient.BodyMultipart
				}
				d.Body = apiclient.Body{Type: typ}
				if m, ok := ex.(map[string]any); ok {
					keys := sortedKeys(m)
					for _, k := range keys {
						d.Body.Fields = append(d.Body.Fields, apiclient.KV{Name: k, Value: fmt.Sprint(m[k])})
					}
				}
			case "application/xml":
				d.Body = apiclient.Body{Type: apiclient.BodyXML}
			default:
				d.Body = apiclient.Body{Type: apiclient.BodyText, Raw: fmt.Sprint(ex)}
			}
			break
		}
	}
	desc, _ := op["description"].(string)
	return &Item{Kind: "rest", Name: name, Description: desc, Request: &d}
}

func anySlice(v any) []any {
	s, _ := v.([]any)
	return s
}

func sortedKeys(m map[string]any) []string {
	k := make([]string, 0, len(m))
	for x := range m {
		k = append(k, x)
	}
	sort.Strings(k)
	return k
}

func (o *oapi) exampleOf(p map[string]any) string {
	if ex, ok := p["example"]; ok {
		return fmt.Sprint(ex)
	}
	if sc, _ := o.deref(p["schema"]).(map[string]any); sc != nil {
		if ex, ok := sc["example"]; ok {
			return fmt.Sprint(ex)
		}
		if def, ok := sc["default"]; ok {
			return fmt.Sprint(def)
		}
	}
	return ""
}

func (o *oapi) bodyExample(mt map[string]any) any {
	if ex, ok := mt["example"]; ok {
		return ex
	}
	if exs, _ := mt["examples"].(map[string]any); len(exs) > 0 {
		for _, k := range sortedKeys(exs) {
			if e, _ := o.deref(exs[k]).(map[string]any); e != nil {
				if v, ok := e["value"]; ok {
					return v
				}
			}
		}
	}
	return o.fromSchema(mt["schema"], 0)
}

// fromSchema builds a minimal value from a schema: examples and defaults first, then the type's zero.
func (o *oapi) fromSchema(v any, depth int) any {
	sc, _ := o.deref(v).(map[string]any)
	if sc == nil || depth > 8 {
		return nil
	}
	if ex, ok := sc["example"]; ok {
		return ex
	}
	if def, ok := sc["default"]; ok {
		return def
	}
	if en, _ := sc["enum"].([]any); len(en) > 0 {
		return en[0]
	}
	for _, k := range []string{"allOf", "oneOf", "anyOf"} {
		if list, _ := sc[k].([]any); len(list) > 0 {
			if k != "allOf" {
				return o.fromSchema(list[0], depth+1)
			}
			out := map[string]any{}
			for _, s := range list {
				if m, ok := o.fromSchema(s, depth+1).(map[string]any); ok {
					for kk, vv := range m {
						out[kk] = vv
					}
				}
			}
			return out
		}
	}
	typ, _ := sc["type"].(string)
	if ts, ok := sc["type"].([]any); ok && len(ts) > 0 {
		typ, _ = ts[0].(string)
	}
	switch typ {
	case "object", "":
		props, _ := sc["properties"].(map[string]any)
		if props == nil && typ == "" {
			return nil
		}
		out := map[string]any{}
		for _, k := range sortedKeys(props) {
			out[k] = o.fromSchema(props[k], depth+1)
		}
		return out
	case "array":
		if it := o.fromSchema(sc["items"], depth+1); it != nil {
			return []any{it}
		}
		return []any{}
	case "integer", "number":
		return 0
	case "boolean":
		return false
	case "string":
		switch sc["format"] {
		case "date-time":
			return "2026-01-01T00:00:00Z"
		case "date":
			return "2026-01-01"
		case "uuid":
			return "{{uuid}}"
		case "email":
			return "user@example.org"
		}
		return ""
	}
	return nil
}
