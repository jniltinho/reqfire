package cmd

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"regexp"
	"strings"

	"github.com/jniltinho/reqfire/internal/apiclient"
	"github.com/jniltinho/reqfire/internal/client"
	"github.com/jniltinho/reqfire/internal/service"
)

// clientAPI is the API client as the http and collection commands use it: the local service (acting as the OS user,
// no console history) or a console reached with --server (acting as the token's user).
type clientAPI interface {
	envID(name string) (uint, error)
	send(ctx context.Context, in service.SendInput) (*apiclient.Response, error)
	prepare(in service.SendInput) (*service.PrepareResult, error)
	collections() ([]service.ItemView, error)
	tree(id uint) ([]service.ItemView, error)
	runStart(in service.CollRunInput) (*service.RunView, error)
	runExec(ctx context.Context, id string, each func(service.RunStep)) (*service.RunView, error)
	importText(in service.ClientImportInput) (*service.ClientImportResult, error)
	export(id uint, format string) ([]byte, error)
}

// openClientAPI picks the remote console when --server is set, the local database otherwise.
func openClientAPI() (clientAPI, error) {
	if c := remote(); c != nil {
		return remoteAPI{c}, nil
	}
	s, _, err := open("cli")
	if err != nil {
		return nil, err
	}
	return localAPI{s: s, p: cliPrincipal()}, nil
}

// pickEnv finds a named environment (not the global one, which always applies).
func pickEnv(envs []service.EnvView, name string) (uint, error) {
	var names []string
	for _, e := range envs {
		if e.Global {
			continue
		}
		if e.Name == name {
			return e.ID, nil
		}
		names = append(names, e.Name)
	}
	for _, e := range envs {
		if !e.Global && strings.EqualFold(e.Name, name) {
			return e.ID, nil
		}
	}
	if len(names) == 0 {
		return 0, fmt.Errorf("no environment %q: none is defined yet (API Client → Environments)", name)
	}
	return 0, fmt.Errorf("no environment %q (there are: %s)", name, strings.Join(names, ", "))
}

type localAPI struct {
	s *service.Service
	p *service.Principal
}

func (l localAPI) envID(name string) (uint, error) { return pickEnv(l.s.Environments(), name) }
func (l localAPI) send(ctx context.Context, in service.SendInput) (*apiclient.Response, error) {
	return l.s.ClientSend(ctx, l.p, in)
}
func (l localAPI) prepare(in service.SendInput) (*service.PrepareResult, error) {
	return l.s.ClientPrepare(l.p, in)
}
func (l localAPI) collections() ([]service.ItemView, error) { return l.s.Collections(), nil }
func (l localAPI) tree(id uint) ([]service.ItemView, error) { return l.s.CollectionTree(id) }
func (l localAPI) runStart(in service.CollRunInput) (*service.RunView, error) {
	return l.s.ClientRunStart(l.p, in)
}
func (l localAPI) runExec(ctx context.Context, id string, each func(service.RunStep)) (*service.RunView, error) {
	return l.s.ClientRunExec(ctx, l.p, id, each)
}
func (l localAPI) importText(in service.ClientImportInput) (*service.ClientImportResult, error) {
	return l.s.ClientImport(l.p, in)
}
func (l localAPI) export(id uint, format string) ([]byte, error) {
	_, b, err := l.s.ClientExport(id, format)
	return b, err
}

type remoteAPI struct{ c *client.Client }

func (r remoteAPI) envID(name string) (uint, error) {
	var envs []service.EnvView
	if err := r.c.Do("GET", "/client/environments", nil, &envs); err != nil {
		return 0, err
	}
	return pickEnv(envs, name)
}

func (r remoteAPI) send(ctx context.Context, in service.SendInput) (*apiclient.Response, error) {
	var out apiclient.Response
	b, err := r.c.RawContext(ctx, "POST", "/client/send", in)
	if err != nil {
		return nil, err
	}
	return &out, json.Unmarshal(b, &out)
}

func (r remoteAPI) prepare(in service.SendInput) (*service.PrepareResult, error) {
	var out service.PrepareResult
	return &out, r.c.Do("POST", "/client/prepare", in, &out)
}

func (r remoteAPI) collections() ([]service.ItemView, error) {
	var out []service.ItemView
	return out, r.c.Do("GET", "/client/collections", nil, &out)
}

func (r remoteAPI) tree(id uint) ([]service.ItemView, error) {
	var out []service.ItemView
	return out, r.c.Do("GET", fmt.Sprintf("/client/collections/%d/tree", id), nil, &out)
}

func (r remoteAPI) runStart(in service.CollRunInput) (*service.RunView, error) {
	var out service.RunView
	return &out, r.c.Do("POST", "/client/runs", in, &out)
}

// runExec opens the run's stream: results arrive as the server records them.
func (r remoteAPI) runExec(ctx context.Context, id string, each func(service.RunStep)) (*service.RunView, error) {
	var final *service.RunView
	err := r.c.Stream(ctx, "POST", "/client/runs/"+url.PathEscape(id)+"/stream", nil, func(line []byte) error {
		var ev struct {
			Type   string           `json:"type"`
			Step   service.RunStep  `json:"step"`
			Run    *service.RunView `json:"run"`
			Detail string           `json:"detail"`
		}
		if err := json.Unmarshal(line, &ev); err != nil {
			return fmt.Errorf("unreadable stream line: %w", err)
		}
		switch ev.Type {
		case "result":
			each(ev.Step)
		case "done":
			final = ev.Run
		case "error":
			return fmt.Errorf("%s", ev.Detail)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	if final == nil {
		return nil, fmt.Errorf("the stream ended before the run did")
	}
	return final, nil
}

func (r remoteAPI) importText(in service.ClientImportInput) (*service.ClientImportResult, error) {
	var out service.ClientImportResult
	return &out, r.c.Do("POST", "/client/import", in, &out)
}

func (r remoteAPI) export(id uint, format string) ([]byte, error) {
	return r.c.Raw("GET", fmt.Sprintf("/client/collections/%d/export?format=%s", id, url.QueryEscape(format)), nil)
}

var unsafeFile = regexp.MustCompile(`[^A-Za-z0-9._-]+`)

// exportName is the file an exported collection is written to by default.
func exportName(name, format string) string {
	n := strings.Trim(unsafeFile.ReplaceAllString(name, "_"), "_")
	if n == "" {
		n = "collection"
	}
	if format == "hoppscotch" {
		return n + ".hoppscotch.json"
	}
	return n + ".postman_collection.json"
}
