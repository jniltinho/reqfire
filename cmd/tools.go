package cmd

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"fmt"
	"log/slog"
	"math/big"
	mrand "math/rand/v2"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/spf13/cobra"

	"github.com/jniltinho/reqfire/internal/service"
)

func randomPassword() string {
	const chars = "abcdefghijkmnpqrstuvwxyzABCDEFGHJKLMNPQRSTUVWXYZ23456789"
	b := make([]byte, 16)
	for i := range b {
		n, _ := rand.Int(rand.Reader, big.NewInt(int64(len(chars))))
		b[i] = chars[n.Int64()]
	}
	return string(b)
}

func init() {
	// seed
	var loginConn, loginUser string
	seed := &cobra.Command{Use: "seed DIR", Short: "Register the request files and cookie exports of a directory (base/) in the database",
		Long: "Register the request files and cookie exports of a directory: one scenario per request, one log\n" +
			"connection per cookie export, the hosts as authorized targets and the \"seed\" plan with every scenario. Cookies and bodies are sealed with the secret key.\n" +
			"With --login-conn/--login-user and REQFIRE_LOGIN_PASSWORD that connection signs in with a username and password.",
		Args: cobra.ExactArgs(1),
		RunE: local(func(s *service.Service, a []string) error {
			rep, err := s.Seed(cliPrincipal(), a[0], service.SeedOptions{LoginConn: loginConn, LoginUser: loginUser,
				LoginPassword: os.Getenv("REQFIRE_LOGIN_PASSWORD")})
			if err != nil {
				return err
			}
			s.Audit(cliPrincipal(), "seed", a[0], "ok", fmt.Sprintf("scenarios %v, connections %v", rep.Scenarios, rep.Connections))
			if jsonOut {
				return printJSON(rep)
			}
			fmt.Printf("scenarios:    %v\nbodies added: %v\nconnections:  %v\ntargets:      %v\nplans:        %v\n", rep.Scenarios, rep.Variants, rep.Connections, rep.Targets, rep.Plans)
			for _, w := range rep.Warnings {
				fmt.Println("warning:", w)
			}
			return nil
		})}
	seed.Flags().StringVar(&loginConn, "login-conn", "", "connection to switch to username/password sign-in")
	seed.Flags().StringVar(&loginUser, "login-user", "", "username of that sign-in")
	root.AddCommand(seed)

	// probe
	var count int
	var variant string
	probe := &cobra.Command{Use: "probe SCENARIO|URL", Short: "Send one request (or --count in a row) and show where the time went", Args: cobra.ExactArgs(1),
		RunE: func(_ *cobra.Command, a []string) error {
			in := service.ProbeInput{Count: count, Variant: variant}
			if strings.HasPrefix(a[0], "http://") || strings.HasPrefix(a[0], "https://") {
				in.URL = a[0]
			} else {
				in.Scenario = a[0]
			}
			var res any
			if c := remote(); c != nil {
				var r json.RawMessage
				if err := c.Do("POST", "/probe", in, &r); err != nil {
					return err
				}
				res = r
			} else {
				s, _, err := open("cli")
				if err != nil {
					return err
				}
				r, err := s.Probe(context.Background(), in)
				if err != nil {
					return err
				}
				if !jsonOut {
					var rows [][]string
					for i, o := range r.Results {
						e := o.Error
						rows = append(rows, []string{fmt.Sprint(i + 1), fmt.Sprint(o.Status), f1(o.DNS), f1(o.Connect), f1(o.TLS), f1(o.TTFB), f1(o.Transfer), f1(o.Total), fmt.Sprint(o.Bytes), e})
					}
					table([]string{"#", "STATUS", "DNSms", "CONNECTms", "TLSms", "TTFBms", "TRANSFERms", "TOTALms", "BYTES", "ERROR"}, rows)
					if len(r.Results) > 0 {
						last := r.Results[len(r.Results)-1]
						for k, v := range last.Outcomes {
							fmt.Printf("%s = %s\n", k, v)
						}
					}
					return nil
				}
				res = r
			}
			return printJSON(res)
		}}
	probe.Flags().IntVar(&count, "count", 1, "requests in a row (at most 50)")
	probe.Flags().StringVar(&variant, "variant", "", "body of the scenario to send")
	root.AddCommand(probe)

	// mock
	var addr string
	var minMS, maxMS int
	var failRate float64
	mock := &cobra.Command{Use: "mock", Short: "Serve a fake JSON API (any path) with fictitious data, to try the tool",
		RunE: func(*cobra.Command, []string) error {
			if _, err := loadConfig(); err != nil {
				return err
			}
			ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
			defer stop()
			srv := &http.Server{Addr: addr, Handler: mockHandler(minMS, maxMS, failRate), ReadHeaderTimeout: 10 * time.Second}
			go func() { <-ctx.Done(); _ = srv.Close() }()
			slog.Info("mock listening", "addr", "http://"+addr)
			if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
				return err
			}
			return nil
		}}
	mock.Flags().StringVar(&addr, "addr", "127.0.0.1:9090", "listen address")
	mock.Flags().IntVar(&minMS, "min-ms", 40, "fastest answer")
	mock.Flags().IntVar(&maxMS, "max-ms", 400, "slowest answer")
	mock.Flags().Float64Var(&failRate, "fail-rate", 0.03, "share of answers with success false")
	root.AddCommand(mock)
}

func f1(v float64) string { return fmt.Sprintf("%.1f", v) }

// mockHandler answers any path with {"success", "id", "status"}, with invented values only.
func mockHandler(minMS, maxMS int, failRate float64) http.Handler {
	status := []string{"approved", "approved", "pending", "denied"}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		d := minMS
		if maxMS > minMS {
			// a long tail: most answers are fast, a few are slow
			d = minMS + int(float64(maxMS-minMS)*mrand.Float64()*mrand.Float64())
		}
		time.Sleep(time.Duration(d) * time.Millisecond)
		body := map[string]any{"success": mrand.Float64() >= failRate, "id": fmt.Sprintf("MOCK-%08d", mrand.IntN(1e8)),
			"status": status[mrand.IntN(len(status))]}
		if body["success"] == false {
			body["error"] = "failure simulated by the mock"
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(body)
	})
}
