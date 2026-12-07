package cmd

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/jniltinho/reqfire/internal/model"
	"github.com/jniltinho/reqfire/internal/report"
	"github.com/jniltinho/reqfire/internal/server"
	"github.com/jniltinho/reqfire/internal/service"
)

func group(use, short string, subs ...*cobra.Command) *cobra.Command {
	c := &cobra.Command{Use: use, Short: short}
	c.AddCommand(subs...)
	root.AddCommand(c)
	return c
}

func local(fn func(s *service.Service, args []string) error) func(*cobra.Command, []string) error {
	return func(_ *cobra.Command, args []string) error {
		if serverURL != "" {
			return fmt.Errorf("this command works on the local database only (drop --server)")
		}
		s, _, err := open("cli")
		if err != nil {
			return err
		}
		return fn(s, args)
	}
}

func uid(v string) (uint, error) {
	n, err := strconv.ParseUint(strings.TrimPrefix(v, "#"), 10, 32)
	if err != nil {
		return 0, fmt.Errorf("%q is not an id", v)
	}
	return uint(n), nil
}

func init() {
	// scenarios
	var importConn, importPrefix string
	scImport := &cobra.Command{Use: "import FILE", Short: "Import a request file (a URL line followed by its JSON body, repeated)", Args: cobra.ExactArgs(1),
		RunE: local(func(s *service.Service, a []string) error {
			b, err := os.ReadFile(a[0])
			if err != nil {
				return err
			}
			res, err := s.ImportRequests(b, importConn)
			if err != nil {
				return err
			}
			if importPrefix != "" {
				for i, n := range res.Created {
					to := importPrefix + regexp.MustCompile(`-\d+$`).ReplaceAllString(n, "")
					if err := s.RenameScenario(n, to); err != nil {
						return err
					}
					res.Created[i] = to
				}
			}
			if jsonOut {
				return printJSON(res)
			}
			fmt.Printf("created: %v\nbodies added: %v\nunchanged: %v\n", res.Created, res.Variants, res.Skipped)
			for _, e := range res.Errors {
				fmt.Printf("line %d: %s\n", e.Line, e.Error)
			}
			return nil
		})}
	scImport.Flags().StringVar(&importConn, "log-connection", "", "log connection of the new scenarios")
	scImport.Flags().StringVar(&importPrefix, "prefix", "", "prefix of the new scenarios' names (e.g. mock-)")
	group("scenario", "Manage the stored scenarios",
		&cobra.Command{Use: "list", Short: "List the scenarios", RunE: local(func(s *service.Service, _ []string) error {
			list := s.Scenarios("")
			if jsonOut {
				return printJSON(list)
			}
			var rows [][]string
			for _, v := range list {
				rows = append(rows, []string{strconv.Itoa(int(v.ID)), v.Name, v.Type, v.Method, v.URL, v.AuthType, strconv.Itoa(len(v.Variants))})
			}
			table([]string{"ID", "NAME", "TYPE", "METHOD", "URL", "AUTH", "BODIES"}, rows)
			return nil
		})},
		scImport,
		&cobra.Command{Use: "export NAME", Short: "Print a scenario as JSON (without secret values)", Args: cobra.ExactArgs(1),
			RunE: local(func(s *service.Service, a []string) error {
				sc, err := s.ScenarioByName(a[0])
				if err != nil {
					return err
				}
				return printJSON(s.ExportScenario(sc))
			})},
		&cobra.Command{Use: "delete NAME", Short: "Delete a scenario", Args: cobra.ExactArgs(1),
			RunE: local(func(s *service.Service, a []string) error {
				sc, err := s.ScenarioByName(a[0])
				if err != nil {
					return err
				}
				_, err = s.DeleteScenario(sc.ID)
				if err == nil {
					s.Audit(cliPrincipal(), "scenario.delete", sc.Name, "ok", "")
				}
				return err
			})},
	)

	// plans
	group("plan", "Manage the JSON test plans",
		&cobra.Command{Use: "list", Short: "List the plans", RunE: local(func(s *service.Service, _ []string) error {
			var rows [][]string
			for _, p := range s.Plans() {
				rows = append(rows, []string{strconv.Itoa(int(p.ID)), p.Name, strconv.Itoa(p.Version), p.Description})
			}
			table([]string{"ID", "NAME", "VERSION", "DESCRIPTION"}, rows)
			return nil
		})},
		&cobra.Command{Use: "validate FILE", Short: "Check a plan file against the schema and the stored scenarios", Args: cobra.ExactArgs(1),
			RunE: local(func(s *service.Service, a []string) error {
				b, err := os.ReadFile(a[0])
				if err != nil {
					return err
				}
				if _, errs := s.ValidatePlan(string(b)); errs != nil {
					for _, e := range errs {
						fmt.Printf("%s: %s\n", e.Path, e.Message)
					}
					return exitCode{1, "the plan is not valid"}
				}
				fmt.Println("valid")
				return nil
			})},
		&cobra.Command{Use: "import FILE", Short: "Store (or replace) a plan file", Args: cobra.ExactArgs(1),
			RunE: local(func(s *service.Service, a []string) error {
				b, err := os.ReadFile(a[0])
				if err != nil {
					return err
				}
				var head struct{ Name string }
				_ = json.Unmarshal(b, &head)
				id := uint(0)
				if p, err := s.PlanByName(head.Name); err == nil {
					id = p.ID
				}
				p, err := s.SavePlan(id, string(b))
				if err != nil {
					return err
				}
				fmt.Printf("plan %s version %d stored\n", p.Name, p.Version)
				return nil
			})},
		&cobra.Command{Use: "export NAME", Short: "Print a stored plan", Args: cobra.ExactArgs(1),
			RunE: local(func(s *service.Service, a []string) error {
				p, err := s.PlanByName(a[0])
				if err != nil {
					return err
				}
				fmt.Println(p.Document)
				return nil
			})},
	)

	// runs and reports
	var limit int
	runsList := &cobra.Command{Use: "list", Short: "List the latest runs", RunE: func(*cobra.Command, []string) error {
		var items []model.Run
		if c := remote(); c != nil {
			var pg struct{ Items []model.Run }
			if err := c.Do("GET", fmt.Sprintf("/runs?limit=%d", limit), nil, &pg); err != nil {
				return err
			}
			items = pg.Items
		} else {
			s, _, err := open("cli")
			if err != nil {
				return err
			}
			items, _ = s.Runs(service.RunFilter{Limit: limit})
		}
		if jsonOut {
			return printJSON(items)
		}
		var rows [][]string
		for _, r := range items {
			rows = append(rows, []string{strconv.Itoa(int(r.ID)), r.CreatedAt.Local().Format("2006-01-02 15:04"), r.EntryName, r.Status, r.Verdict,
				strconv.FormatInt(r.Requests, 10), strconv.FormatInt(r.Errors, 10), report.Ms(r.P95US), fmt.Sprintf("%.1f", r.RPS), r.StartedBy})
		}
		table([]string{"ID", "CREATED", "SCENARIO", "STATUS", "VERDICT", "REQ", "ERR", "P95ms", "RPS", "BY"}, rows)
		return nil
	}}
	runsList.Flags().IntVarP(&limit, "limit", "n", 20, "how many")
	group("runs", "Look at past runs",
		runsList,
		&cobra.Command{Use: "show ID", Short: "Print a run's results", Args: cobra.ExactArgs(1), RunE: func(_ *cobra.Command, a []string) error {
			id, err := uid(a[0])
			if err != nil {
				return err
			}
			if c := remote(); c != nil {
				var d service.RunDetail
				if err := c.Do("GET", fmt.Sprintf("/runs/%d", id), nil, &d); err != nil {
					return err
				}
				printDetail(&d)
				return nil
			}
			s, _, err := open("cli")
			if err != nil {
				return err
			}
			d, err := s.Run(id)
			if err != nil {
				return err
			}
			printDetail(d)
			return nil
		}},
		&cobra.Command{Use: "cancel ID", Short: "Cancel a queued or running run", Args: cobra.ExactArgs(1), RunE: func(_ *cobra.Command, a []string) error {
			id, err := uid(a[0])
			if err != nil {
				return err
			}
			if c := remote(); c != nil {
				return c.Do("POST", fmt.Sprintf("/runs/%d/cancel", id), nil, nil)
			}
			s, _, err := open("cli")
			if err != nil {
				return err
			}
			_, err = s.CancelRun(id)
			return err
		}},
	)
	var out, lang, part, kind string
	rep := &cobra.Command{Use: "report ID", Short: "Write a run's report: PDF (default) or CSV (--part summary|seconds|samples)", Args: cobra.ExactArgs(1),
		RunE: func(_ *cobra.Command, a []string) error {
			id, err := uid(a[0])
			if err != nil {
				return err
			}
			if !report.ValidKind(kind) {
				return fmt.Errorf("--kind must be full or summary")
			}
			pdf := strings.HasSuffix(strings.ToLower(out), ".pdf") || (out == "" && part == "")
			if out == "" {
				out = fmt.Sprintf("run-%d.pdf", id)
				if !pdf {
					out = fmt.Sprintf("run-%d-%s.csv", id, part)
				}
			}
			if c := remote(); c != nil {
				path := fmt.Sprintf("/runs/%d/report.pdf?lang=%s&kind=%s", id, lang, kind)
				if !pdf {
					path = fmt.Sprintf("/runs/%d/report.csv?part=%s", id, part)
				}
				b, err := c.Raw("GET", path, nil)
				if err != nil {
					return err
				}
				return os.WriteFile(out, b, 0o644)
			}
			s, _, err := open("cli")
			if err != nil {
				return err
			}
			d, err := s.Run(id)
			if err != nil {
				return err
			}
			f, err := os.Create(out)
			if err != nil {
				return err
			}
			defer f.Close()
			if pdf {
				st := s.Settings()
				if lang == "" {
					lang = st.Report.Lang
				}
				logo, mime := s.Logo()
				err = report.PDF(f, d, report.Options{Kind: kind, Version: server.Version, Lang: lang, Branding: st.Report, AppName: st.AppName, Logo: logo, LogoType: strings.TrimPrefix(mime, "image/")})
			} else if part == "seconds" {
				err = report.SecondsCSV(f, d.Seconds)
			} else {
				err = report.SummaryCSV(f, d)
			}
			if err == nil {
				fmt.Println(out)
			}
			return err
		}}
	rep.Flags().StringVarP(&out, "output", "o", "", "output file (.pdf or .csv)")
	rep.Flags().StringVar(&lang, "lang", "", "pt-BR or en")
	rep.Flags().StringVar(&part, "part", "", "CSV part: summary or seconds")
	rep.Flags().StringVar(&kind, "kind", report.KindFull, "PDF report: full or summary")
	root.AddCommand(rep)

	// users and tokens
	var role, fullName string
	userAdd := &cobra.Command{Use: "add USERNAME", Short: "Create a user (the password is read from REQFIRE_NEW_PASSWORD or generated)", Args: cobra.ExactArgs(1),
		RunE: local(func(s *service.Service, a []string) error {
			pw := os.Getenv("REQFIRE_NEW_PASSWORD")
			gen := pw == ""
			if gen {
				pw = randomPassword()
			}
			u, err := s.SaveUser(0, service.UserInput{Username: a[0], FullName: fullName, Role: role, Enabled: true, Password: pw})
			if err != nil {
				return err
			}
			s.Audit(cliPrincipal(), "user.create", u.Username, "ok", "")
			if gen {
				fmt.Printf("user %s created; password: %s\n", u.Username, pw)
			}
			return nil
		})}
	userAdd.Flags().StringVar(&role, "role", "operator", "admin, operator or viewer")
	userAdd.Flags().StringVar(&fullName, "name", "", "full name")
	group("user", "Manage the console's users",
		&cobra.Command{Use: "list", Short: "List the users", RunE: local(func(s *service.Service, _ []string) error {
			var rows [][]string
			for _, u := range s.Users() {
				rows = append(rows, []string{u.Username, u.FullName, u.Role, strconv.FormatBool(u.Enabled)})
			}
			table([]string{"USERNAME", "NAME", "ROLE", "ENABLED"}, rows)
			return nil
		})},
		userAdd,
		&cobra.Command{Use: "reset-password USERNAME", Short: "Set a new generated password", Args: cobra.ExactArgs(1),
			RunE: local(func(s *service.Service, a []string) error {
				for _, u := range s.Users() {
					if u.Username == a[0] {
						pw := randomPassword()
						if _, err := s.SaveUser(u.ID, service.UserInput{Username: u.Username, FullName: u.FullName, Role: u.Role, Enabled: true, Password: pw, Lang: u.Lang}); err != nil {
							return err
						}
						s.Audit(cliPrincipal(), "user.password-reset", u.Username, "ok", "")
						fmt.Printf("new password of %s: %s\n", u.Username, pw)
						return nil
					}
				}
				return fmt.Errorf("no user %s", a[0])
			})},
	)
	var days int
	tokCreate := &cobra.Command{Use: "create USERNAME NAME", Short: "Create an API token for a user (printed once)", Args: cobra.ExactArgs(2),
		RunE: local(func(s *service.Service, a []string) error {
			for _, u := range s.Users() {
				if u.Username == a[0] {
					tok, _, err := s.CreateToken(&u, a[1], days)
					if err != nil {
						return err
					}
					s.Audit(cliPrincipal(), "token.create", u.Username+"/"+a[1], "ok", "")
					fmt.Println(tok)
					return nil
				}
			}
			return fmt.Errorf("no user %s", a[0])
		})}
	tokCreate.Flags().IntVar(&days, "days", 90, "validity in days (0: no expiry)")
	group("token", "API tokens for the --server mode and CI", tokCreate)

	// targets and log connections
	var note string
	tgAdd := &cobra.Command{Use: "add HOST", Short: "Authorize a host (or *.domain) to receive load: only test systems you may load", Args: cobra.ExactArgs(1),
		RunE: local(func(s *service.Service, a []string) error {
			t, err := s.AuthorizeTarget(cliPrincipal(), a[0], note, true)
			if err != nil {
				return err
			}
			fmt.Println("authorized:", t.Host)
			return nil
		})}
	tgAdd.Flags().StringVar(&note, "note", "", "why this host may be loaded")
	group("target", "Hosts authorized to receive load",
		&cobra.Command{Use: "list", Short: "List the authorized hosts", RunE: local(func(s *service.Service, _ []string) error {
			var rows [][]string
			for _, t := range s.Targets() {
				rows = append(rows, []string{strconv.Itoa(int(t.ID)), t.Host, t.Note, t.AuthorizedBy})
			}
			table([]string{"ID", "HOST", "NOTE", "BY"}, rows)
			return nil
		})},
		tgAdd,
		&cobra.Command{Use: "remove ID", Short: "Remove an authorized host", Args: cobra.ExactArgs(1), RunE: local(func(s *service.Service, a []string) error {
			id, err := uid(a[0])
			if err != nil {
				return err
			}
			_, err = s.DeleteTarget(id)
			return err
		})},
	)
	group("conn", "Log connections (Kibana / OpenSearch Dashboards)",
		&cobra.Command{Use: "list", Short: "List the log connections", RunE: local(func(s *service.Service, _ []string) error {
			var rows [][]string
			for _, c := range s.Connections() {
				rows = append(rows, []string{strconv.Itoa(int(c.ID)), c.Name, c.Kind, c.BaseURL, c.AuthType, c.Index, c.State})
			}
			table([]string{"ID", "NAME", "KIND", "URL", "AUTH", "INDEX", "STATE"}, rows)
			return nil
		})},
		&cobra.Command{Use: "test NAME", Short: "Check the credentials, the index and the duration field", Args: cobra.ExactArgs(1),
			RunE: local(func(s *service.Service, a []string) error {
				c, err := s.ConnectionByName(a[0])
				if err != nil {
					return err
				}
				ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
				defer cancel()
				_, res, err := s.TestConnection(ctx, c.ID)
				if err != nil {
					return err
				}
				fmt.Println(res.Message)
				return nil
			})},
	)
}
