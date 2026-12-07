package service

import (
	"fmt"
	"strings"

	"github.com/jniltinho/reqfire/internal/apiclient"
	"github.com/jniltinho/reqfire/internal/apiclient/convert"
	"github.com/jniltinho/reqfire/internal/model"
)

// ClientImportInput is a file or pasted text to import, into a new collection or an existing one.
type ClientImportInput struct {
	Format       string `json:"format"` // "" detects it
	Text         string `json:"text"`
	CollectionID uint   `json:"collection_id"` // 0: a new collection
}

// ClientImportResult says what an import created and what it skipped.
type ClientImportResult struct {
	Format       string   `json:"format"`
	CollectionID uint     `json:"collection_id,omitempty"`
	Requests     int      `json:"requests"`
	Environments []string `json:"environments"`
	Report       []string `json:"report"`
}

// stripSecrets empties the typed secret values of an item (used when they cannot be bound to a host).
func stripSecrets(a *apiclient.Auth, hs []apiclient.KV) bool {
	cut := false
	typed := func(v string) bool { return v != "" && !strings.Contains(v, "{{") }
	if a != nil {
		for _, p := range []*string{&a.Token, &a.Password, &a.Value} {
			if typed(*p) {
				*p, cut = "", true
			}
		}
	}
	for i := range hs {
		if (hs[i].Secret || apiclient.Sensitive(hs[i].Name)) && typed(hs[i].Value) {
			hs[i].Value, cut = "", true
		}
	}
	return cut
}

// ClientImport imports cURL/HTTPie commands, Postman, OpenAPI or Hoppscotch files. Items that cannot be saved are
// reported by name; the import goes on.
func (s *Service) ClientImport(p *Principal, in ClientImportInput) (*ClientImportResult, error) {
	res, err := convert.Import(in.Format, []byte(in.Text))
	if err != nil {
		return nil, Bad(err.Error())
	}
	out := &ClientImportResult{Format: res.Format, Report: append([]string{}, res.Report...), Environments: []string{}}
	if res.Collection != nil {
		var parent uint
		if in.CollectionID != 0 {
			var c model.ClientItem
			if err := s.DB.First(&c, "id = ? AND kind IN ?", in.CollectionID, []string{model.ItemCollection, model.ItemFolder}).Error; err != nil {
				return nil, NotFound("collection")
			}
			parent = c.ID
			out.CollectionID = c.CollectionID
			if res.Collection.Auth != nil || len(res.Collection.Headers) > 0 {
				out.Report = append(out.Report, "the imported collection's authorization and headers were not applied to "+c.Name)
			}
			for _, ch := range res.Collection.Children {
				s.importItem(p, ch, parent, out)
			}
		} else {
			id := s.importItem(p, res.Collection, 0, out)
			out.CollectionID = id
		}
	}
	for _, e := range res.Envs {
		name := e.Name
		for i := 2; ; i++ {
			var n int64
			s.DB.Model(&model.ClientEnvironment{}).Where("name = ?", name).Count(&n)
			if n == 0 {
				break
			}
			name = fmt.Sprintf("%s (%d)", e.Name, i)
		}
		in := EnvInput{Name: name}
		for _, v := range e.Vars {
			if apiclient.ValidVarName(v.Name) != nil {
				out.Report = append(out.Report, fmt.Sprintf("%s: the variable %q was skipped (not a valid name)", name, v.Name))
				continue
			}
			in.Variables = append(in.Variables, VarView{Name: v.Name, Value: v.Value, Secret: v.Secret})
		}
		if _, err := s.SaveEnvironment(0, in); err != nil {
			// secrets with no host to bind to: keep the variables, leave the secret values out
			for i := range in.Variables {
				if in.Variables[i].Secret {
					in.Variables[i].Value = ""
				}
			}
			if _, err2 := s.SaveEnvironment(0, in); err2 != nil {
				out.Report = append(out.Report, fmt.Sprintf("the environment %s was skipped: %v", name, err))
				continue
			}
			out.Report = append(out.Report, fmt.Sprintf("%s: secret values were left out (set them with their hosts)", name))
		}
		out.Environments = append(out.Environments, name)
	}
	return out, nil
}

func (s *Service) importItem(p *Principal, it *convert.Item, parent uint, out *ClientImportResult) uint {
	in := ItemInput{Kind: it.Kind, Name: it.Name, Description: it.Description, Auth: it.Auth, Headers: it.Headers, Request: it.Request}
	if len([]rune(in.Name)) > 120 {
		in.Name = string([]rune(in.Name)[:120])
	}
	if parent != 0 {
		in.ParentID = &parent
	}
	v, err := s.SaveClientItem(p, 0, in)
	if err != nil {
		cut := stripSecrets(in.Auth, in.Headers)
		if in.Request != nil {
			cut = stripSecrets(&in.Request.Auth, in.Request.Headers) || cut
		}
		if cut {
			v, err = s.SaveClientItem(p, 0, in)
			if err == nil {
				out.Report = append(out.Report, it.Name+": typed secrets were left out (no host to bind them to; type them again)")
			}
		}
	}
	if err != nil {
		out.Report = append(out.Report, fmt.Sprintf("%s skipped: %v", it.Name, err))
		return 0
	}
	if it.Kind == model.ItemREST || it.Kind == model.ItemGraphQL {
		out.Requests++
	}
	for _, c := range it.Children {
		s.importItem(p, c, v.ID, out)
	}
	return v.ID
}

// exportTree rebuilds a collection as a converter item: stored secrets come out marked, never with their values.
func (s *Service) exportTree(id uint) (*convert.Item, error) {
	tree, err := s.CollectionTree(id)
	if err != nil {
		return nil, err
	}
	nodes := map[uint]*convert.Item{}
	var root *convert.Item
	for i := range tree {
		v := tree[i]
		n := &convert.Item{Kind: v.Kind, Name: v.Name, Description: v.Description, Auth: v.Auth, Headers: v.Headers, Request: v.Request}
		nodes[v.ID] = n
		if i == 0 {
			root = n
			continue
		}
		if v.ParentID != nil {
			if p, ok := nodes[*v.ParentID]; ok {
				p.Children = append(p.Children, n)
			}
		}
	}
	return root, nil
}

// ClientExport writes a collection as a Postman v2.1 or Hoppscotch file, with every secret value left out.
func (s *Service) ClientExport(id uint, format string) (string, []byte, error) {
	root, err := s.exportTree(id)
	if err != nil {
		return "", nil, err
	}
	var b []byte
	switch format {
	case "", "postman":
		b, err = convert.ExportPostman(root)
		format = "postman_collection"
	case "hoppscotch":
		b, err = convert.ExportHoppscotch(root)
	default:
		return "", nil, Bad("format: postman or hoppscotch")
	}
	return root.Name + "." + format + ".json", b, err
}

// ClientExportEnv writes an environment as a Postman environment file; secret values are left out.
func (s *Service) ClientExportEnv(id uint) (string, []byte, error) {
	e, err := s.Environment(id)
	if err != nil {
		return "", nil, err
	}
	ce := convert.Env{Name: e.Name}
	for _, v := range e.Variables {
		ce.Vars = append(ce.Vars, convert.Var{Name: v.Name, Value: v.Value, Secret: v.Secret})
	}
	b, err := convert.ExportPostmanEnv(ce)
	return e.Name + ".postman_environment.json", b, err
}
