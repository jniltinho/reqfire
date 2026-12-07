package server

import (
	"bytes"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/labstack/echo/v5"

	"github.com/jniltinho/reqfire/internal/engine"
	"github.com/jniltinho/reqfire/internal/logs"
	"github.com/jniltinho/reqfire/internal/model"
	"github.com/jniltinho/reqfire/internal/plan"
	"github.com/jniltinho/reqfire/internal/probe"
	"github.com/jniltinho/reqfire/internal/report"
	"github.com/jniltinho/reqfire/internal/service"
)

// routes is the whole API: every route with the permission it needs and its audit action.
func (srv *Server) routes() {
	s := srv.S

	// session
	srv.add("GET", "/health", permNone, "health", srv.health)
	srv.add("GET", "/branding/logo", permNone, "branding.logo", func(c *echo.Context) error {
		b, mime := s.Logo()
		if b == nil {
			return c.NoContent(http.StatusNoContent)
		}
		return c.Blob(200, mime, b)
	})
	srv.add("POST", "/auth/login", permNone, "auth.login", srv.login)
	srv.add("POST", "/auth/logout", permSelf, "auth.logout", func(c *echo.Context) error {
		if t, ok := c.Get("token").(string); ok {
			s.Logout(t)
			s.CloseRealtime(service.SessionKey(t), "signed out")
		}
		// signing out in the desktop window also ends its being remembered
		srv.cookie(c, "", -1)
		if srv.desktop != nil && srv.desktop.window(c.Request()) {
			if err := s.ForgetWindow(principal(c).UserID); err != nil {
				return fmt.Errorf("signed out, but the window may still open signed in: %w", err)
			}
		}
		return c.NoContent(http.StatusNoContent)
	})
	srv.add("GET", "/auth/me", permSelf, "auth.me", func(c *echo.Context) error {
		v := srv.me(c.Get("user").(*model.User))
		// the desktop window, started while the administrator password is still the generated one, must choose it
		if t, _ := c.Get("token").(string); srv.desktop != nil && srv.desktop.window(c.Request()) {
			v.Setup = srv.desktop.isSetup(t)
		}
		return c.JSON(200, v)
	})
	srv.add("POST", "/auth/password", permSelf, "auth.password", func(c *echo.Context) error {
		var in struct{ Current, Password string }
		if err := c.Bind(&in); err != nil {
			return err
		}
		keep, _ := c.Get("token").(string)
		return noContent(c, s.ChangePassword(principal(c).UserID, in.Current, in.Password, keep))
	})
	srv.add("PUT", "/auth/lang", permSelf, "auth.lang", func(c *echo.Context) error {
		var in struct{ Lang string }
		if err := c.Bind(&in); err != nil {
			return err
		}
		return noContent(c, s.SetLang(principal(c).UserID, in.Lang))
	})
	srv.add("PUT", "/auth/theme", permSelf, "auth.theme", func(c *echo.Context) error {
		var in struct{ Theme string }
		if err := c.Bind(&in); err != nil {
			return err
		}
		return noContent(c, s.SetTheme(principal(c).UserID, in.Theme))
	})
	srv.add("GET", "/tokens", permSelf, "token.list", func(c *echo.Context) error { return c.JSON(200, s.Tokens(principal(c).UserID)) })
	srv.add("POST", "/tokens", permSelf, "token.create", func(c *echo.Context) error {
		var in struct {
			Name string `json:"name"`
			Days int    `json:"days"`
		}
		if err := c.Bind(&in); err != nil {
			return err
		}
		target(c, in.Name)
		tok, row, err := s.CreateToken(c.Get("user").(*model.User), in.Name, in.Days)
		if err != nil {
			return err
		}
		return c.JSON(201, map[string]any{"token": tok, "info": row})
	})
	srv.add("DELETE", "/tokens/:id", permSelf, "token.revoke", func(c *echo.Context) error {
		t, err := s.RevokeToken(principal(c), id(c))
		if t != nil {
			target(c, t.Name)
		}
		return noContent(c, err)
	})

	srv.add("GET", "/dashboard", permRead, "dashboard.read", func(c *echo.Context) error { return c.JSON(200, s.Dashboard()) })

	// scenarios
	srv.add("GET", "/scenarios", permRead, "scenario.list", func(c *echo.Context) error { return c.JSON(200, s.Scenarios(c.QueryParam("type"))) })
	// a log filter as it will be searched: the plain form (field = value, "," and ";") turned into the search syntax
	srv.add("GET", "/log-filter", permRead, "log.filter", func(c *echo.Context) error {
		// combined: with the connection's base filter (base), as the search will send it
		return c.JSON(200, map[string]string{"query": logs.Normalize(c.QueryParam("q")),
			"combined": logs.Combine(c.QueryParam("base"), c.QueryParam("q"))})
	})
	srv.add("GET", "/scenario-types", permRead, "scenario.types", func(c *echo.Context) error { return c.JSON(200, s.ScenarioTypes()) })
	srv.add("GET", "/scenarios/:id", permRead, "scenario.read", func(c *echo.Context) error {
		v, err := s.Scenario(id(c))
		return reply(c, v, err)
	})
	saveScenario := func(c *echo.Context) error {
		var in service.ScenarioInput
		if err := c.Bind(&in); err != nil {
			return err
		}
		target(c, in.Name)
		set := map[string]string{"token": in.Token, "password": in.Password}
		if in.Cookies != nil {
			set["cookies"] = *in.Cookies
		}
		detail(c, service.SecretsSet(set))
		v, warn, err := s.SaveScenario(id(c), in)
		if err != nil {
			return err
		}
		return c.JSON(200, map[string]any{"scenario": v, "warnings": warn})
	}
	srv.add("POST", "/scenarios", permManage, "scenario.create", saveScenario)
	srv.add("PUT", "/scenarios/:id", permManage, "scenario.update", saveScenario)
	srv.add("DELETE", "/scenarios/:id", permManage, "scenario.delete", func(c *echo.Context) error {
		sc, err := s.DeleteScenario(id(c))
		if sc != nil {
			target(c, sc.Name)
		}
		return noContent(c, err)
	})
	srv.add("POST", "/scenarios/:id/duplicate", permManage, "scenario.duplicate", func(c *echo.Context) error {
		v, err := s.DuplicateScenario(id(c))
		if v != nil {
			target(c, v.Name)
		}
		return reply(c, v, err)
	})
	srv.audited("GET", "/scenarios/:id/variants", permOperate, "scenario.bodies", func(c *echo.Context) error {
		sc, vs, err := s.Variants(id(c))
		if sc != nil {
			target(c, sc.Name)
		}
		return reply(c, vs, err)
	})
	srv.add("POST", "/scenarios/:id/cookies", permManage, "scenario.cookies", func(c *echo.Context) error {
		var in struct{ Cookies string }
		if err := c.Bind(&in); err != nil {
			return err
		}
		detail(c, "secrets set: cookies")
		v, warn, err := s.ImportCookies(id(c), in.Cookies)
		if v != nil {
			target(c, v.Name)
		}
		if err != nil {
			return err
		}
		return c.JSON(200, map[string]any{"scenario": v, "warnings": warn})
	})
	srv.add("POST", "/scenarios/import", permManage, "scenario.import", func(c *echo.Context) error {
		var in struct {
			Text          string `json:"text"`
			LogConnection string `json:"log_connection"`
		}
		if err := c.Bind(&in); err != nil {
			return err
		}
		res, err := s.ImportRequests([]byte(in.Text), in.LogConnection)
		if res != nil {
			detail(c, fmt.Sprintf("created %v, bodies added to %v", res.Created, res.Variants))
		}
		return reply(c, res, err)
	})
	srv.add("GET", "/scenarios/:id/export", permRead, "scenario.export", func(c *echo.Context) error {
		var sc model.Scenario
		if err := s.DB.First(&sc, id(c)).Error; err != nil {
			return service.NotFound("scenario")
		}
		return c.JSON(200, s.ExportScenario(&sc))
	})

	// plans
	srv.add("GET", "/plans", permRead, "plan.list", func(c *echo.Context) error { return c.JSON(200, s.Plans()) })
	srv.add("GET", "/plans/schema", permRead, "plan.schema", func(c *echo.Context) error {
		return c.Blob(200, "application/schema+json", plan.Schema)
	})
	srv.add("GET", "/plans/:id", permRead, "plan.read", func(c *echo.Context) error {
		var p model.Plan
		if err := s.DB.First(&p, id(c)).Error; err != nil {
			return service.NotFound("plan")
		}
		return c.JSON(200, p)
	})
	srv.add("POST", "/plans/validate", permRead, "plan.validate", func(c *echo.Context) error {
		var in struct{ Document string }
		if err := c.Bind(&in); err != nil {
			return err
		}
		_, errs := s.ValidatePlan(in.Document)
		if errs == nil {
			errs = plan.Errors{}
		}
		return c.JSON(200, map[string]any{"valid": len(errs) == 0, "errors": errs})
	})
	savePlan := func(c *echo.Context) error {
		var in struct{ Document string }
		if err := c.Bind(&in); err != nil {
			return err
		}
		p, err := s.SavePlan(id(c), in.Document)
		if p != nil {
			target(c, p.Name)
		}
		return reply(c, p, err)
	}
	srv.add("POST", "/plans", permManage, "plan.create", savePlan)
	srv.add("PUT", "/plans/:id", permManage, "plan.update", savePlan)
	srv.add("DELETE", "/plans/:id", permManage, "plan.delete", func(c *echo.Context) error {
		p, err := s.DeletePlan(id(c))
		if p != nil {
			target(c, p.Name)
		}
		return noContent(c, err)
	})
	srv.add("POST", "/plans/:id/run", permOperate, "plan.run", func(c *echo.Context) error {
		var in struct{ Notes string }
		_ = c.Bind(&in)
		var p model.Plan
		if err := s.DB.First(&p, id(c)).Error; err != nil {
			return service.NotFound("plan")
		}
		target(c, p.Name)
		group, runs, err := s.StartPlan(principal(c), origin(c), p.Name, in.Notes)
		if err != nil {
			return err
		}
		return c.JSON(201, map[string]any{"group": group, "runs": runs})
	})

	// log connections
	srv.add("GET", "/connections", permRead, "connection.list", func(c *echo.Context) error { return c.JSON(200, s.Connections()) })
	saveConn := func(c *echo.Context) error {
		var in service.ConnInput
		if err := c.Bind(&in); err != nil {
			return err
		}
		target(c, in.Name)
		detail(c, service.SecretsSet(map[string]string{"secret": in.Secret}))
		v, err := s.SaveConnection(id(c), in)
		return reply(c, v, err)
	}
	srv.add("POST", "/connections", permManage, "connection.create", saveConn)
	srv.add("PUT", "/connections/:id", permManage, "connection.update", saveConn)
	srv.add("DELETE", "/connections/:id", permManage, "connection.delete", func(c *echo.Context) error {
		v, err := s.DeleteConnection(id(c))
		if v != nil {
			target(c, v.Name)
		}
		return noContent(c, err)
	})
	// try log filters on a connection: how many documents of the last hours match, with a sample
	srv.audited("POST", "/log-filter/check", permOperate, "connection.check", func(c *echo.Context) error {
		var in service.LogCheckInput
		if err := c.Bind(&in); err != nil {
			return err
		}
		if in.Hours <= 0 {
			in.Hours = 24
		}
		v, res, err := s.CheckLogFilter(c.Request().Context(), in)
		if v != nil {
			target(c, v.Name)
		}
		if res != nil {
			detail(c, fmt.Sprintf("%d documents in %dh: %s", res.Total, in.Hours, res.Query))
		}
		return reply(c, res, err)
	})
	srv.audited("POST", "/connections/:id/test", permOperate, "connection.test", func(c *echo.Context) error {
		v, res, err := s.TestConnection(c.Request().Context(), id(c))
		if v != nil {
			target(c, v.Name)
		}
		return reply(c, res, err)
	})

	// probe
	srv.audited("POST", "/probe", permOperate, "probe", func(c *echo.Context) error {
		var in service.ProbeInput
		if err := c.Bind(&in); err != nil {
			return err
		}
		target(c, in.Scenario+in.URL)
		in.Owner, in.Principal = service.Owner(principal(c)), principal(c)
		if c.QueryParam("stream") == "1" {
			return srv.probeStream(c, in)
		}
		res, err := s.Probe(c.Request().Context(), in)
		return reply(c, res, err)
	})

	srv.clientRoutes()
	srv.clientRealtimeRoutes()

	// runs
	srv.add("GET", "/runs", permRead, "run.list", func(c *echo.Context) error {
		f := service.RunFilter{Status: c.QueryParam("status"), Origin: c.QueryParam("origin"), Type: c.QueryParam("type"),
			Scenario: c.QueryParam("scenario"), Plan: c.QueryParam("plan"), Group: c.QueryParam("group"), Text: c.QueryParam("q"),
			Limit: qint(c, "limit"), Offset: qint(c, "offset")}
		if t, err := time.ParseInLocation("2006-01-02", c.QueryParam("from"), time.Local); err == nil {
			f.From = t
		}
		if t, err := time.ParseInLocation("2006-01-02", c.QueryParam("to"), time.Local); err == nil {
			f.To = t.AddDate(0, 0, 1)
		}
		items, total := s.Runs(f)
		return c.JSON(200, page{items, total})
	})
	srv.add("POST", "/runs", permOperate, "run.start", func(c *echo.Context) error {
		var in service.RunInput
		if err := c.Bind(&in); err != nil {
			return err
		}
		target(c, in.Scenario)
		r, err := s.StartRun(principal(c), origin(c), in)
		if err != nil {
			return err
		}
		target(c, fmt.Sprintf("run #%d %s", r.ID, r.EntryName))
		return c.JSON(201, r)
	})
	srv.add("GET", "/runs/:id", permRead, "run.read", func(c *echo.Context) error {
		d, err := s.Run(id(c))
		return reply(c, d, err)
	})
	srv.add("GET", "/runs/:id/live", permRead, "run.live", func(c *echo.Context) error {
		after := -1
		if v := c.QueryParam("after"); v != "" {
			after, _ = strconv.Atoi(v)
		}
		l, err := s.LiveRun(id(c), after)
		return reply(c, l, err)
	})
	srv.add("POST", "/runs/:id/cancel", permOperate, "run.cancel", func(c *echo.Context) error {
		r, err := s.CancelRun(id(c))
		if r != nil {
			target(c, fmt.Sprintf("run #%d", r.ID))
		}
		return noContent(c, err)
	})
	srv.add("DELETE", "/runs/:id", permAdmin, "run.delete", func(c *echo.Context) error {
		r, err := s.DeleteRun(id(c))
		if r != nil {
			target(c, fmt.Sprintf("run #%d", r.ID))
		}
		return noContent(c, err)
	})
	srv.add("POST", "/runs/:id/logs", permOperate, "run.logs", func(c *echo.Context) error {
		target(c, fmt.Sprintf("run #%d", id(c)))
		if err := s.FetchRunLogs(c.Request().Context(), id(c)); err != nil {
			return err
		}
		d, err := s.Run(id(c))
		return reply(c, d, err)
	})
	srv.add("GET", "/runs/:id/samples", permRead, "run.samples", func(c *echo.Context) error {
		var rows []model.Sample
		limit := qint(c, "limit")
		if limit <= 0 || limit > 5000 {
			limit = 1000
		}
		q := s.DB.Where("run_id = ?", id(c)).Order("seq").Limit(limit).Offset(qint(c, "offset"))
		if c.QueryParam("errors") == "1" {
			q = q.Where("err_class <> ''")
		}
		q.Find(&rows)
		return c.JSON(200, rows)
	})
	srv.audited("GET", "/runs/:id/report.pdf", permRead, "run.report", func(c *echo.Context) error {
		d, err := s.Run(id(c))
		if err != nil {
			return err
		}
		opt := srv.pdfOptions(c)
		opt.Kind = c.QueryParam("kind")
		name := fmt.Sprintf("run-%d.pdf", d.Run.ID)
		switch opt.Kind {
		case "", report.KindFull:
		case report.KindSummary:
			name = fmt.Sprintf("run-%d-summary.pdf", d.Run.ID)
		default:
			return service.Bad("kind must be full or summary")
		}
		target(c, fmt.Sprintf("run #%d pdf %s", d.Run.ID, opt.Kind))
		var b bytes.Buffer
		if err := report.PDF(&b, d, opt); err != nil {
			return err
		}
		return attach(c, name, "application/pdf", b.Bytes())
	})
	srv.audited("GET", "/runs/:id/report.csv", permRead, "run.report", func(c *echo.Context) error {
		d, err := s.Run(id(c))
		if err != nil {
			return err
		}
		target(c, fmt.Sprintf("run #%d csv %s", d.Run.ID, c.QueryParam("part")))
		var b bytes.Buffer
		name := fmt.Sprintf("run-%d-summary.csv", d.Run.ID)
		switch c.QueryParam("part") {
		case "seconds":
			name = fmt.Sprintf("run-%d-seconds.csv", d.Run.ID)
			err = report.SecondsCSV(&b, d.Seconds)
		case "samples":
			return srv.samplesCSV(c, d.Run.ID)
		default:
			err = report.SummaryCSV(&b, d)
		}
		if err != nil {
			return err
		}
		return attach(c, name, "text/csv; charset=utf-8", b.Bytes())
	})
	srv.audited("GET", "/runs/:id/report.xml", permRead, "run.report", func(c *echo.Context) error {
		d, err := s.Run(id(c))
		if err != nil {
			return err
		}
		target(c, fmt.Sprintf("run #%d junit", d.Run.ID))
		if d.Run.Status == model.StatusQueued || d.Run.Status == model.StatusRunning {
			return service.Conflict("the run has not ended: its JUnit report is available once it ends")
		}
		var b bytes.Buffer
		if err := report.JUnit(&b, []*service.RunDetail{d}); err != nil {
			return err
		}
		return attach(c, fmt.Sprintf("run-%d.xml", d.Run.ID), "application/xml; charset=utf-8", b.Bytes())
	})
	srv.add("GET", "/profiles", permRead, "profile.list", func(c *echo.Context) error {
		mode := c.QueryParam("mode")
		if mode == "" {
			mode = engine.ModeLoad
		}
		if mode != engine.ModeLoad && mode != engine.ModeLatency && mode != engine.ModeRate {
			return service.Bad("mode must be load, latency or rate")
		}
		limit := s.Settings().Limits.MaxAgents
		if mode == engine.ModeRate {
			limit = engine.MaxRate
		}
		base := qint(c, "base")
		type profile struct {
			Name     string `json:"name"`
			Levels   []int  `json:"levels"`
			Duration string `json:"duration"`
			RampUp   string `json:"ramp_up"`
		}
		out := []profile{}
		for _, name := range plan.ProfileNames() {
			st, err := plan.ExpandProfile(name, base, mode, limit)
			if err != nil {
				return err
			}
			out = append(out, profile{name, st.Levels, st.Duration.D().String(), st.RampUp.D().String()})
		}
		return c.JSON(200, out)
	})
	// Prometheus scrape: any reader (a viewer API token), not audited (a scrape every 15 s would flood the trail)
	srv.add("GET", "/metrics", permRead, "metrics", func(c *echo.Context) error {
		var b bytes.Buffer
		if err := s.Metrics(c.Request().Context(), &b); err != nil {
			return err
		}
		h := c.Response().Header()
		h.Set("Cache-Control", "no-store")
		return c.Blob(200, "text/plain; version=0.0.4; charset=utf-8", b.Bytes())
	})
	srv.add("GET", "/compare", permRead, "run.compare", func(c *echo.Context) error {
		cmp, err := s.Compare(ids(c.QueryParam("ids")))
		if err != nil {
			return err
		}
		switch c.QueryParam("format") {
		case "csv":
			var b bytes.Buffer
			if err := report.CompareCSV(&b, cmp); err != nil {
				return err
			}
			return attach(c, "compare.csv", "text/csv; charset=utf-8", b.Bytes())
		case "pdf":
			var b bytes.Buffer
			if err := report.ComparePDF(&b, cmp, srv.pdfOptions(c)); err != nil {
				return err
			}
			return attach(c, "compare.pdf", "application/pdf", b.Bytes())
		}
		return c.JSON(200, cmp)
	})

	// settings and targets
	srv.add("GET", "/settings", permRead, "settings.read", func(c *echo.Context) error { return c.JSON(200, s.Settings()) })
	srv.add("PUT", "/settings", permAdmin, "settings.update", func(c *echo.Context) error {
		var in service.Settings
		if err := c.Bind(&in); err != nil {
			return err
		}
		was := s.Settings().Client.AnyHost
		if err := s.SaveSettings(in); err != nil {
			return err
		}
		if in.Client.AnyHost != was {
			detail(c, fmt.Sprintf("API client any host: %v → %v", was, in.Client.AnyHost))
		}
		return c.JSON(200, s.Settings())
	})
	srv.add("PUT", "/settings/logo", permAdmin, "settings.logo", func(c *echo.Context) error {
		b, err := io.ReadAll(io.LimitReader(c.Request().Body, 600<<10))
		if err != nil {
			return err
		}
		return noContent(c, s.SaveLogo(b))
	})
	srv.add("DELETE", "/settings/logo", permAdmin, "settings.logo", func(c *echo.Context) error { return noContent(c, s.SaveLogo(nil)) })
	srv.audited("GET", "/settings/export", permAdmin, "settings.export", func(c *echo.Context) error {
		return c.JSON(200, s.Export())
	})
	srv.add("POST", "/settings/import", permAdmin, "settings.import", func(c *echo.Context) error {
		var b service.Bundle
		if err := c.Bind(&b); err != nil {
			return err
		}
		missing, err := s.Import(principal(c), b)
		return reply(c, map[string]any{"missing": missing}, err)
	})
	srv.add("GET", "/targets", permRead, "target.list", func(c *echo.Context) error { return c.JSON(200, s.Targets()) })
	srv.add("POST", "/targets", permAdmin, "target.create", func(c *echo.Context) error {
		var in struct {
			Host      string `json:"host"`
			Note      string `json:"note"`
			Confirmed bool   `json:"confirmed"`
		}
		if err := c.Bind(&in); err != nil {
			return err
		}
		target(c, in.Host)
		t, err := s.AuthorizeTarget(principal(c), in.Host, in.Note, in.Confirmed)
		return reply(c, t, err)
	})
	srv.add("DELETE", "/targets/:id", permAdmin, "target.delete", func(c *echo.Context) error {
		t, err := s.DeleteTarget(id(c))
		if t != nil {
			target(c, t.Host)
		}
		return noContent(c, err)
	})

	// users
	srv.add("GET", "/users", permAdmin, "user.list", func(c *echo.Context) error { return c.JSON(200, s.Users()) })
	saveUser := func(c *echo.Context) error {
		var in service.UserInput
		if err := c.Bind(&in); err != nil {
			return err
		}
		target(c, in.Username)
		detail(c, service.SecretsSet(map[string]string{"password": in.Password}))
		u, err := s.SaveUser(id(c), in)
		return reply(c, u, err)
	}
	srv.add("POST", "/users", permAdmin, "user.create", saveUser)
	srv.add("PUT", "/users/:id", permAdmin, "user.update", saveUser)
	srv.add("DELETE", "/users/:id", permAdmin, "user.delete", func(c *echo.Context) error {
		u, err := s.DeleteUser(principal(c).UserID, id(c))
		if u != nil {
			target(c, u.Username)
		}
		return noContent(c, err)
	})

	// audit
	srv.add("GET", "/events", permAudit, "event.list", func(c *echo.Context) error {
		f := service.EventFilter{Kind: c.QueryParam("kind"), Username: c.QueryParam("username"), Action: c.QueryParam("action"),
			Result: c.QueryParam("result"), Text: c.QueryParam("q"), Limit: qint(c, "limit"), Offset: qint(c, "offset")}
		if t, err := time.ParseInLocation("2006-01-02", c.QueryParam("from"), time.Local); err == nil {
			f.From = t
		}
		if t, err := time.ParseInLocation("2006-01-02", c.QueryParam("to"), time.Local); err == nil {
			f.To = t.AddDate(0, 0, 1)
		}
		items, total := s.Events(f)
		return c.JSON(200, page{items, total})
	})
	srv.add("GET", "/meta", permRead, "meta", func(c *echo.Context) error {
		// only the presets the settings allow, so the console never offers a level the server refuses
		limit := s.Settings().Limits.MaxAgents
		presets := []int{}
		for _, n := range engine.Presets {
			if n <= limit {
				presets = append(presets, n)
			}
		}
		return c.JSON(200, map[string]any{"presets": presets, "max_agents": limit, "version": Version,
			"rate_presets": engine.RatePresets, "max_rate": engine.MaxRate, "profiles": plan.ProfileNames()})
	})
}

// origin is "api" for a call with an API token, "web" for the console.
func origin(c *echo.Context) string {
	if p := principal(c); p != nil && p.Token != "" {
		return "api"
	}
	return "web"
}

func ids(v string) []uint {
	var out []uint
	for _, p := range strings.Split(v, ",") {
		if n, err := strconv.ParseUint(strings.TrimSpace(p), 10, 32); err == nil {
			out = append(out, uint(n))
		}
	}
	return out
}

func (srv *Server) pdfOptions(c *echo.Context) report.Options {
	st := srv.S.Settings()
	lang := c.QueryParam("lang")
	if lang == "" {
		lang = st.Report.Lang
	}
	logo, mime := srv.S.Logo()
	return report.Options{Version: Version, Lang: lang, Branding: st.Report, AppName: st.AppName, Logo: logo, LogoType: strings.TrimPrefix(mime, "image/")}
}

func attach(c *echo.Context, name, mime string, b []byte) error {
	c.Response().Header().Set("Content-Disposition", `attachment; filename="`+name+`"`)
	return c.Blob(200, mime, b)
}

// samplesCSV streams the raw samples in pages, so a large run is not held in memory.
func (srv *Server) samplesCSV(c *echo.Context, runID uint) error {
	if !srv.S.SamplesRetained(runID) {
		return service.Conflict("the raw samples of this run are no longer stored (retention)")
	}
	w := c.Response()
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="run-%d-samples.csv"`, runID))
	w.WriteHeader(200)
	cw := csv.NewWriter(w)
	_ = report.SamplesHeader(cw)
	var last int64
	for {
		var rows []model.Sample
		srv.S.DB.Where("run_id = ? AND seq > ?", runID, last).Order("seq").Limit(5000).Find(&rows)
		for i := range rows {
			_ = report.SampleRow(cw, &rows[i])
		}
		cw.Flush()
		if len(rows) < 5000 {
			return cw.Error()
		}
		last = rows[len(rows)-1].Seq
	}
}

// probeStream answers a probe as NDJSON, one line per event: "start" with the count, "result" for each repetition as
// soon as it ends, then "done" with the summary (or "error"). Closing the request (the console's Cancel) stops the
// probe: the request in flight is cut and nothing more is sent.
func (srv *Server) probeStream(c *echo.Context, in service.ProbeInput) error {
	r, err := srv.S.ProbeRequest(&in)
	if err != nil {
		return err // before the stream opens: a normal problem answer
	}
	w := c.Response()
	w.Header().Set("Content-Type", "application/x-ndjson")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Accel-Buffering", "no")
	w.WriteHeader(http.StatusOK)
	rc := http.NewResponseController(w)
	enc := json.NewEncoder(w)
	send := func(v any) {
		_ = enc.Encode(v)
		_ = rc.Flush()
	}
	send(map[string]any{"type": "start", "count": in.Count})
	res, err := srv.S.ProbeRun(c.Request().Context(), r, in, func(i int, o probe.One) {
		send(map[string]any{"type": "result", "index": i, "result": o})
	})
	if err != nil {
		detail(c, "failed: "+err.Error())
		send(map[string]any{"type": "error", "detail": err.Error()})
		return nil
	}
	if res.Cancelled {
		detail(c, fmt.Sprintf("cancelled after %d of %d", len(res.Results), in.Count))
	}
	send(map[string]any{"type": "done", "result": res})
	return nil
}

func reply(c *echo.Context, v any, err error) error {
	if err != nil {
		return err
	}
	return c.JSON(http.StatusOK, v)
}

func noContent(c *echo.Context, err error) error {
	if err != nil {
		return err
	}
	return c.NoContent(http.StatusNoContent)
}

func (srv *Server) cookie(c *echo.Context, value string, maxAge int) {
	c.SetCookie(&http.Cookie{Name: srv.cookieName, Value: value, Path: "/", HttpOnly: true, SameSite: http.SameSiteLaxMode,
		Secure: srv.Cfg.SecureCookie, MaxAge: maxAge})
}

type meView struct {
	ID       uint     `json:"id"`
	Username string   `json:"username"`
	FullName string   `json:"full_name"`
	Role     string   `json:"role"`
	Lang     string   `json:"lang"`
	Theme    string   `json:"theme,omitempty"`
	Perms    []string `json:"perms"`
	Version  string   `json:"version"`
	Setup    bool     `json:"setup,omitempty"`
}

func (srv *Server) me(u *model.User) meView {
	lang := u.Lang
	if lang == "" {
		lang = srv.S.Settings().DefaultLang
	}
	return meView{ID: u.ID, Username: u.Username, FullName: u.FullName, Role: u.Role, Lang: lang, Theme: u.Theme, Perms: rolePerms[u.Role], Version: Version}
}

func (srv *Server) login(c *echo.Context) error {
	var in struct {
		Username, Password string
		Remember           bool // desktop window only: open signed in from now on
	}
	if err := c.Bind(&in); err != nil {
		return err
	}
	token, u, err := srv.S.Login(in.Username, in.Password, clientIP(c.Request()))
	if err != nil {
		return err
	}
	srv.rememberWindow(c, u, in.Remember)
	srv.cookie(c, token, 0)
	return c.JSON(http.StatusOK, srv.me(u))
}

// health is healthy with the database readable: the runs execute in this same process.
func (srv *Server) health(c *echo.Context) error {
	st := srv.S.Settings()
	cause := ""
	if db, err := srv.S.DB.DB(); err != nil || db.Ping() != nil {
		cause = "database"
	}
	body := map[string]any{"status": "ok", "version": Version, "name": st.AppName, "lang": st.DefaultLang}
	// only the window's own listener is told so: a browser of the network gets the plain web console
	if srv.desktop != nil && srv.desktop.window(c.Request()) {
		body["desktop"] = true
	}
	if cause != "" {
		body["status"], body["cause"] = "unhealthy", cause
		return c.JSON(http.StatusServiceUnavailable, body)
	}
	return c.JSON(http.StatusOK, body)
}
