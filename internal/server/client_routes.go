package server

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"

	"github.com/labstack/echo/v5"

	"github.com/jniltinho/reqfire/internal/apiclient"
	"github.com/jniltinho/reqfire/internal/service"
)

// limitBody caps what a client route reads: the request body limit plus room for its JSON (files come base64).
func (srv *Server) limitBody(c *echo.Context) {
	n := srv.S.Settings().Client.RequestBytes*4/3 + 1<<20
	c.Request().Body = http.MaxBytesReader(c.Response(), c.Request().Body, n)
}

func bindLimited(srv *Server, c *echo.Context, v any) error {
	srv.limitBody(c)
	if err := c.Bind(v); err != nil {
		var mbe *http.MaxBytesError
		if asMaxBytes(err, &mbe) {
			return &service.Error{Status: 413, Title: "Too large", Detail: "the request is larger than the API client's request body limit"}
		}
		return err
	}
	return nil
}

// clientRoutes is the API client: collections, environments, sending, history and cookie sessions.
func (srv *Server) clientRoutes() {
	s := srv.S

	// collections and their items
	srv.add("GET", "/client/collections", permRead, "client.collection.list", func(c *echo.Context) error { return c.JSON(200, s.Collections()) })
	srv.add("GET", "/client/collections/:id/tree", permRead, "client.collection.read", func(c *echo.Context) error {
		v, err := s.CollectionTree(id(c))
		return reply(c, v, err)
	})
	srv.add("GET", "/client/items/:id", permRead, "client.item.read", func(c *echo.Context) error {
		v, err := s.ClientItem(id(c))
		return reply(c, v, err)
	})
	saveItem := func(c *echo.Context) error {
		var in service.ItemInput
		if err := bindLimited(srv, c, &in); err != nil {
			return err
		}
		target(c, in.Name)
		v, err := s.SaveClientItem(principal(c), id(c), in)
		return reply(c, v, err)
	}
	srv.add("POST", "/client/items", permManage, "client.item.create", saveItem)
	srv.add("PUT", "/client/items/:id", permManage, "client.item.update", saveItem)
	srv.add("DELETE", "/client/items/:id", permManage, "client.item.delete", func(c *echo.Context) error {
		it, n, err := s.DeleteClientItem(id(c))
		target(c, it.Name)
		return reply(c, map[string]int{"requests": n}, err)
	})
	srv.add("POST", "/client/items/:id/move", permManage, "client.item.move", func(c *echo.Context) error {
		var in service.MoveInput
		if err := c.Bind(&in); err != nil {
			return err
		}
		v, err := s.MoveClientItem(principal(c), id(c), in)
		target(c, v.Name)
		return reply(c, v, err)
	})
	srv.add("POST", "/client/items/:id/duplicate", permManage, "client.item.duplicate", func(c *echo.Context) error {
		v, err := s.DuplicateClientItem(principal(c), id(c))
		target(c, v.Name)
		return reply(c, v, err)
	})

	// import (cURL/HTTPie commands, Postman, OpenAPI, Hoppscotch) and export (Postman, Hoppscotch): never a secret value
	srv.add("POST", "/client/import", permManage, "client.import", func(c *echo.Context) error {
		var in service.ClientImportInput
		if err := bindLimited(srv, c, &in); err != nil {
			return err
		}
		v, err := s.ClientImport(principal(c), in)
		if v != nil {
			detail(c, fmt.Sprintf("%s: %d requests, %d environments", v.Format, v.Requests, len(v.Environments)))
		}
		return reply(c, v, err)
	})
	srv.add("GET", "/client/collections/:id/export", permRead, "client.export", func(c *echo.Context) error {
		name, b, err := s.ClientExport(id(c), c.QueryParam("format"))
		if err != nil {
			return err
		}
		target(c, name)
		return attach(c, safeName(name), "application/json", b)
	})
	srv.add("GET", "/client/environments/:id/export", permRead, "client.env.export", func(c *echo.Context) error {
		name, b, err := s.ClientExportEnv(id(c))
		if err != nil {
			return err
		}
		target(c, name)
		return attach(c, safeName(name), "application/json", b)
	})

	// environments
	srv.add("GET", "/client/environments", permRead, "client.env.list", func(c *echo.Context) error { return c.JSON(200, s.Environments()) })
	srv.add("GET", "/client/environments/:id", permRead, "client.env.read", func(c *echo.Context) error {
		v, err := s.Environment(id(c))
		return reply(c, v, err)
	})
	saveEnv := func(c *echo.Context) error {
		var in service.EnvInput
		if err := bindLimited(srv, c, &in); err != nil {
			return err
		}
		target(c, in.Name)
		v, err := s.SaveEnvironment(id(c), in)
		return reply(c, v, err)
	}
	srv.add("POST", "/client/environments", permManage, "client.env.create", saveEnv)
	srv.add("PUT", "/client/environments/:id", permManage, "client.env.update", saveEnv)
	srv.add("DELETE", "/client/environments/:id", permManage, "client.env.delete", func(c *echo.Context) error {
		e, err := s.DeleteEnvironment(id(c))
		target(c, e.Name)
		return noContent(c, err)
	})
	srv.add("POST", "/client/environments/:id/duplicate", permManage, "client.env.duplicate", func(c *echo.Context) error {
		v, err := s.DuplicateEnvironment(id(c))
		target(c, v.Name)
		return reply(c, v, err)
	})

	// prepare (preview) and send: the send audits each attempt itself; a preview sends nothing and is not audited
	srv.selfAudited("POST", "/client/prepare", permOperate, "client.prepare", func(c *echo.Context) error {
		var in service.SendInput
		if err := bindLimited(srv, c, &in); err != nil {
			return err
		}
		v, err := s.ClientPrepare(principal(c), in)
		return reply(c, v, err)
	})
	srv.selfAudited("POST", "/client/send", permOperate, "client.send", func(c *echo.Context) error {
		var in service.SendInput
		if err := bindLimited(srv, c, &in); err != nil {
			return err
		}
		v, err := s.ClientSend(c.Request().Context(), principal(c), in)
		return reply(c, v, err)
	})

	srv.selfAudited("POST", "/client/graphql/schema", permOperate, "client.introspect", func(c *echo.Context) error {
		var in service.SendInput
		if err := bindLimited(srv, c, &in); err != nil {
			return err
		}
		v, err := s.ClientIntrospect(c.Request().Context(), principal(c), in)
		return reply(c, v, err)
	})

	// snippets (nothing is sent) and the prepared request the Probe page repeats
	srv.add("POST", "/client/snippet", permOperate, "client.snippet", func(c *echo.Context) error {
		var in service.SnippetInput
		if err := bindLimited(srv, c, &in); err != nil {
			return err
		}
		v, err := s.ClientSnippet(in)
		return reply(c, map[string]string{"code": v}, err)
	})
	srv.add("GET", "/client/prepared/:pid", permOperate, "client.prepared", func(c *echo.Context) error {
		v, err := s.ClientPrepared(principal(c), c.Param("pid"))
		return reply(c, v, err)
	})

	// the scenario bridge: a scenario opened as a tab shows its first body (audited like the body route), and a tab
	// saved as a scenario
	srv.audited("GET", "/client/scenario-request/:id", permOperate, "client.scenario.open", func(c *echo.Context) error {
		v, err := s.ScenarioRequest(id(c))
		if v != nil {
			target(c, v.Name)
		}
		return reply(c, v, err)
	})
	srv.add("POST", "/client/scenario", permManage, "client.scenario.save", func(c *echo.Context) error {
		var in service.AsScenarioInput
		if err := bindLimited(srv, c, &in); err != nil {
			return err
		}
		target(c, in.Name)
		v, warn, err := s.ClientSaveScenario(in)
		return reply(c, map[string]any{"scenario": v, "warnings": warn}, err)
	})

	// collection runs: create, then open the stream (it sends); stop by id or by closing the stream
	srv.add("POST", "/client/runs", permOperate, "client.run.start", func(c *echo.Context) error {
		var in service.CollRunInput
		if err := c.Bind(&in); err != nil {
			return err
		}
		v, err := s.ClientRunStart(principal(c), in)
		if v != nil {
			target(c, v.Name)
		}
		return reply(c, v, err)
	})
	srv.add("GET", "/client/runs/:rid", permOperate, "client.run.read", func(c *echo.Context) error {
		v, err := s.ClientRunGet(principal(c), c.Param("rid"))
		return reply(c, v, err)
	})
	srv.add("POST", "/client/runs/:rid/stop", permOperate, "client.run.stop", func(c *echo.Context) error {
		v, err := s.ClientRunStop(principal(c), c.Param("rid"))
		return reply(c, v, err)
	})
	srv.selfAudited("POST", "/client/runs/:rid/stream", permOperate, "client.run.stream", func(c *echo.Context) error {
		p := principal(c)
		v, err := s.ClientRunGet(p, c.Param("rid"))
		if err != nil {
			return err
		}
		send := ndjson(c)
		send(map[string]any{"type": "start", "run": v})
		res, err := s.ClientRunExec(c.Request().Context(), p, c.Param("rid"), func(st service.RunStep) {
			send(map[string]any{"type": "result", "step": st})
		})
		if err != nil {
			send(map[string]any{"type": "error", "detail": err.Error()})
			return nil
		}
		send(map[string]any{"type": "done", "run": res})
		return nil
	})

	// history (each user's own)
	srv.add("GET", "/client/history", permSelf, "client.history.list", func(c *echo.Context) error {
		items, total := s.History(principal(c), service.HistoryFilter{Text: c.QueryParam("q"), Kind: c.QueryParam("kind"),
			Limit: qint(c, "limit"), Offset: qint(c, "offset")})
		return c.JSON(200, page{items, total})
	})
	srv.add("GET", "/client/history/:id", permSelf, "client.history.read", func(c *echo.Context) error {
		v, err := s.HistoryItem(principal(c), id(c))
		return reply(c, v, err)
	})
	srv.add("DELETE", "/client/history/:id", permSelf, "client.history.delete", func(c *echo.Context) error {
		return c.JSON(200, map[string]int64{"deleted": s.DeleteHistory(principal(c), id(c))})
	})
	srv.add("DELETE", "/client/history", permSelf, "client.history.clear", func(c *echo.Context) error {
		return c.JSON(200, map[string]int64{"deleted": s.DeleteHistory(principal(c), 0)})
	})

	// cookie sessions of the tabs
	srv.add("GET", "/client/cookies/:session", permOperate, "client.cookies.read", func(c *echo.Context) error {
		return c.JSON(200, s.CookieSession(principal(c), c.Param("session")))
	})
	srv.add("PUT", "/client/cookies/:session", permOperate, "client.cookies.update", func(c *echo.Context) error {
		var in []apiclientCookie
		if err := c.Bind(&in); err != nil {
			return err
		}
		return c.JSON(200, s.SetCookieSession(principal(c), c.Param("session"), in))
	})
}

type apiclientCookie = apiclient.JarCookie

// safeName keeps a download's file name to letters, digits, dot, dash and underscore.
func safeName(n string) string {
	b := []rune(n)
	for i, r := range b {
		if !(r == '.' || r == '-' || r == '_' || r >= '0' && r <= '9' || r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z') {
			b[i] = '_'
		}
	}
	return string(b)
}

// ndjson opens a streamed answer, one JSON value per line, each flushed as it is written.
func ndjson(c *echo.Context) func(any) {
	w := c.Response()
	w.Header().Set("Content-Type", "application/x-ndjson")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Accel-Buffering", "no")
	w.WriteHeader(http.StatusOK)
	rc := http.NewResponseController(w)
	enc := json.NewEncoder(w)
	return func(v any) {
		_ = enc.Encode(v)
		_ = rc.Flush()
	}
}

func asMaxBytes(err error, target **http.MaxBytesError) bool { return errors.As(err, target) }
