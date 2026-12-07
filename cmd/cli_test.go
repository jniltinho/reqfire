package cmd

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jniltinho/reqfire/internal/apiclient"
	"github.com/jniltinho/reqfire/internal/config"
	"github.com/jniltinho/reqfire/internal/database"
	"github.com/jniltinho/reqfire/internal/model"
	"github.com/jniltinho/reqfire/internal/server"
	"github.com/jniltinho/reqfire/internal/service"
)

// The test binary runs itself as the command line (REQFIRE_CLI_TEST=1), so flags, stdin, stdout and exit codes are the
// real ones.
func TestMain(m *testing.M) {
	if os.Getenv("REQFIRE_CLI_TEST") == "1" {
		Execute()
		os.Exit(0)
	}
	os.Exit(m.Run())
}

type cliResult struct {
	code           int
	stdout, stderr string
}

// cli runs the command line against a data directory.
func cli(t *testing.T, dataDir string, args ...string) cliResult {
	t.Helper()
	return cliIn(t, dataDir, nil, args...)
}

// cliIn is cli with stdin (nil: /dev/null).
func cliIn(t *testing.T, dataDir string, stdin io.Reader, args ...string) cliResult {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	c := exec.CommandContext(ctx, os.Args[0], args...)
	c.Env = append(os.Environ(), "REQFIRE_CLI_TEST=1", config.Prefix+"DATA_DIR="+dataDir, config.Prefix+"SERVER=", config.Prefix+"TOKEN=",
		"USER=tester")
	var out, errb bytes.Buffer
	c.Stdout, c.Stderr, c.Stdin = &out, &errb, stdin
	err := c.Run()
	code := 0
	if ee, ok := err.(*exec.ExitError); ok {
		code = ee.ExitCode()
	} else if err != nil {
		t.Fatal(err)
	}
	return cliResult{code, out.String(), errb.String()}
}

// fixture records what it receives: /echo answers JSON, /status/NNN answers NNN, /slow waits, /upload hashes the file
type seen struct {
	Method, Path, Query, Body, ContentType string
	Header                                 http.Header
	FileSHA, FileName                      string
}

type fixture struct {
	*httptest.Server
	mu   sync.Mutex
	hits []seen
}

func newFixture(t *testing.T) *fixture {
	f := &fixture{}
	f.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		s := seen{Method: r.Method, Path: r.URL.Path, Query: r.URL.RawQuery, Header: r.Header.Clone(), ContentType: r.Header.Get("Content-Type")}
		if r.URL.Path == "/upload" {
			if file, hdr, err := r.FormFile("doc"); err == nil {
				b, _ := io.ReadAll(file)
				sum := sha256.Sum256(b)
				s.FileSHA, s.FileName = hex.EncodeToString(sum[:]), hdr.Filename
			}
		} else {
			b, _ := io.ReadAll(r.Body)
			s.Body = string(b)
		}
		f.mu.Lock()
		f.hits = append(f.hits, s)
		f.mu.Unlock()
		switch {
		case r.URL.Path == "/slow":
			select {
			case <-time.After(5 * time.Second):
			case <-r.Context().Done():
			}
		case strings.HasPrefix(r.URL.Path, "/status/"):
			code := 200
			_ = json.Unmarshal([]byte(strings.TrimPrefix(r.URL.Path, "/status/")), &code)
			if code >= 300 && code < 400 {
				w.Header().Set("Location", "/echo")
			}
			w.WriteHeader(code)
		default:
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"ok":true,"id":7}`))
		}
	}))
	t.Cleanup(f.Close)
	return f
}

func (f *fixture) last(t *testing.T) seen {
	t.Helper()
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.hits) == 0 {
		t.Fatal("the fixture received nothing")
	}
	return f.hits[len(f.hits)-1]
}

func (f *fixture) count() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.hits)
}

// localData is a data directory with 127.0.0.1 authorized.
func localData(t *testing.T) string {
	dir := t.TempDir()
	if r := cli(t, dir, "target", "add", "127.0.0.1"); r.code != 0 {
		t.Fatalf("target add: %d %s", r.code, r.stderr)
	}
	return dir
}

func openDB(t *testing.T, dir string) *service.Service {
	t.Helper()
	cfg, _ := config.Load("")
	cfg.DataDir = dir
	db, err := database.Open(cfg.DBPath())
	if err != nil {
		t.Fatal(err)
	}
	box, err := service.OpenBox(db, filepath.Join(dir, "reqfire.key"))
	if err != nil {
		t.Fatal(err)
	}
	s := service.New(db, box, cfg, "test")
	s.EnsureGlobalEnv()
	t.Cleanup(func() {
		if sq, err := db.DB(); err == nil {
			sq.Close()
		}
	})
	return s
}

func TestHTTPCommand(t *testing.T) {
	fx := newFixture(t)
	dir := localData(t)

	// data fields, a raw JSON field and a header
	r := cli(t, dir, "http", "POST", fx.URL+"/echo", "name=ana", "age:=30", "X-Trace:7")
	if r.code != 0 {
		t.Fatalf("POST: %d %s", r.code, r.stderr)
	}
	got := fx.last(t)
	var body map[string]any
	if err := json.Unmarshal([]byte(got.Body), &body); err != nil || body["name"] != "ana" || body["age"] != float64(30) {
		t.Fatalf("body %q", got.Body)
	}
	if got.Method != "POST" || got.Header.Get("X-Trace") != "7" || !strings.HasPrefix(got.ContentType, "application/json") {
		t.Fatalf("request %+v", got)
	}
	if !strings.Contains(r.stdout, `"id": 7`) {
		t.Fatalf("stdout %q", r.stdout)
	}

	// a query parameter
	if r := cli(t, dir, "http", fx.URL+"/echo", "page==2"); r.code != 0 || fx.last(t).Query != "page=2" || fx.last(t).Method != "GET" {
		t.Fatalf("page==2: %d %+v", r.code, fx.last(t))
	}

	// a file part reaches the target intact
	file := filepath.Join(t.TempDir(), "report.bin")
	content := bytes.Repeat([]byte{0, 1, 2, 250, 'x'}, 40000)
	if err := os.WriteFile(file, content, 0o600); err != nil {
		t.Fatal(err)
	}
	if r := cli(t, dir, "http", "--form", "POST", fx.URL+"/upload", "title=q3", "doc@"+file); r.code != 0 {
		t.Fatalf("upload: %d %s", r.code, r.stderr)
	}
	sum := sha256.Sum256(content)
	if up := fx.last(t); up.FileSHA != hex.EncodeToString(sum[:]) || up.FileName != "report.bin" {
		t.Fatalf("upload received %+v", up)
	}

	// a body piped on stdin is sent; a stdin that is not a pipe or a file is not read
	if r := cliIn(t, dir, strings.NewReader(`{"via":"pipe"}`), "http", "POST", fx.URL+"/echo"); r.code != 0 || fx.last(t).Body != `{"via":"pipe"}` {
		t.Fatalf("piped body: %d %q %s", r.code, fx.last(t).Body, r.stderr)
	}
	if r := cli(t, dir, "http", "POST", fx.URL+"/echo"); r.code != 0 || fx.last(t).Body != "" {
		t.Fatalf("no body: %d %q", r.code, fx.last(t).Body)
	}

	// --offline prints the request and sends nothing
	n := fx.count()
	r = cli(t, dir, "http", "--offline", "POST", fx.URL+"/echo", "x=1")
	if r.code != 0 || fx.count() != n || !strings.Contains(r.stdout, "POST "+fx.URL+"/echo") || !strings.Contains(r.stdout, `"x": "1"`) {
		t.Fatalf("offline: %d hits %d→%d %q %s", r.code, n, fx.count(), r.stdout, r.stderr)
	}

	// exit codes
	for _, c := range []struct {
		args []string
		code int
	}{
		{[]string{fx.URL + "/status/404"}, 0},
		{[]string{"--check-status", fx.URL + "/status/200"}, 0},
		{[]string{"--check-status", fx.URL + "/status/302"}, 3},
		{[]string{"--check-status", fx.URL + "/status/404"}, 4},
		{[]string{"--check-status", fx.URL + "/status/503"}, 5},
		{[]string{"--check-status", "--follow", fx.URL + "/status/302"}, 0},
		{[]string{"--timeout", "300ms", fx.URL + "/slow"}, 2},
		{[]string{"http://127.0.0.1:1/closed"}, 1},
	} {
		if r := cli(t, dir, append([]string{"http"}, c.args...)...); r.code != c.code {
			t.Errorf("%v: exit %d, want %d (%s)", c.args, r.code, c.code, r.stderr)
		}
	}

	// an unlisted host: refused, nothing sent, the message says how to authorize it
	r = cli(t, dir, "http", "https://unlisted.example.org/x")
	if r.code != 1 || !strings.Contains(r.stderr, "target add unlisted.example.org") {
		t.Fatalf("unlisted: %d %q", r.code, r.stderr)
	}

	// the local command line is audited under the OS user
	s := openDB(t, dir)
	var ev model.Event
	if err := s.DB.Where("action = ? AND username = ?", "client.send", "cli:tester").Order("id desc").First(&ev).Error; err != nil {
		t.Fatalf("no local audit: %v", err)
	}
	if strings.Contains(ev.Target, "page=") {
		t.Fatalf("query in the audit: %s", ev.Target)
	}
}

func TestCollectionCommand(t *testing.T) {
	fx := newFixture(t)
	dir := localData(t)
	s := openDB(t, dir)
	p := &service.Principal{Username: "cli:tester", Role: model.RoleAdmin}
	coll, err := s.SaveClientItem(p, 0, service.ItemInput{Kind: model.ItemCollection, Name: "Shop"})
	if err != nil {
		t.Fatal(err)
	}
	for _, it := range []struct {
		name  string
		check apiclient.Check
	}{
		{"health", apiclient.Check{Kind: "status", Op: "equals", Value: "200"}},
		{"order", apiclient.Check{Kind: "json", Path: "id", Op: "equals", Value: "8"}},
	} {
		d := apiclient.Draft{Method: "GET", URL: fx.URL + "/echo", Checks: []apiclient.Check{it.check}}
		if _, err := s.SaveClientItem(p, 0, service.ItemInput{Kind: model.ItemREST, Name: it.name, ParentID: &coll.ID, Request: &d}); err != nil {
			t.Fatal(err)
		}
	}
	if sq, err := s.DB.DB(); err == nil {
		sq.Close()
	}

	r := cli(t, dir, "collection", "list")
	if r.code != 0 || !strings.Contains(r.stdout, "Shop") {
		t.Fatalf("list: %d %q %s", r.code, r.stdout, r.stderr)
	}
	r = cli(t, dir, "collection", "run", "Shop")
	if r.code != 1 || !strings.Contains(r.stdout, "check json id equals 8 failed") || !strings.Contains(r.stdout, "1 passed · 1 failed") {
		t.Fatalf("run: %d %q %s", r.code, r.stdout, r.stderr)
	}

	// export, then import into a new collection
	out := filepath.Join(t.TempDir(), "shop.json")
	if r := cli(t, dir, "collection", "export", "Shop", "-o", out); r.code != 0 {
		t.Fatalf("export: %d %s", r.code, r.stderr)
	}
	if r := cli(t, dir, "collection", "import", out); r.code != 0 || !strings.Contains(r.stdout, "Imported 2 requests (postman)") {
		t.Fatalf("import: %d %q %s", r.code, r.stdout, r.stderr)
	}
	if r := cli(t, dir, "collection", "run", "Shop"); r.code != 1 || !strings.Contains(r.stderr, "two collections are named") {
		t.Fatalf("ambiguous name: %d %s", r.code, r.stderr)
	}

	// --help lists both commands
	r = cli(t, dir, "--help")
	if !strings.Contains(r.stdout, "http ") || !strings.Contains(r.stdout, "collection ") {
		t.Fatalf("help: %q", r.stdout)
	}
}

// Remote mode: the command line acts on a running console as the token's user (its history), streaming a run.
func TestRemoteMode(t *testing.T) {
	fx := newFixture(t)
	dir := t.TempDir()
	s := openDB(t, dir)
	if _, err := s.AuthorizeTarget(&service.Principal{Username: "test", Role: model.RoleAdmin}, "127.0.0.1", "", true); err != nil {
		t.Fatal(err)
	}
	u, err := s.SaveUser(0, service.UserInput{Username: "ci", Role: model.RoleOperator, Enabled: true, Password: "password-0123"})
	if err != nil {
		t.Fatal(err)
	}
	var user model.User
	s.DB.First(&user, u.ID)
	tok, _, err := s.CreateToken(&user, "cli", 1)
	if err != nil {
		t.Fatal(err)
	}
	cfg, _ := config.Load("")
	cfg.DataDir = dir
	hs := httptest.NewServer(server.New(s, cfg).E)
	defer hs.Close()

	other := t.TempDir() // the local data directory is never touched
	r := cli(t, other, "--server", hs.URL, "--token", tok, "http", "POST", fx.URL+"/echo", "name=ana")
	if r.code != 0 || !strings.Contains(fx.last(t).Body, `"name":"ana"`) {
		t.Fatalf("remote http: %d %q %s", r.code, r.stdout, r.stderr)
	}
	var h model.ClientHistory
	if err := s.DB.Where("owner = ?", service.Owner(&service.Principal{UserID: user.ID, Username: "ci"})).First(&h).Error; err != nil || h.Method != "POST" {
		t.Fatalf("no history row for the token's user: %v %+v", err, h)
	}
	if _, err := os.Stat(filepath.Join(other, "reqfire.db")); err == nil {
		t.Fatal("remote mode opened a local database")
	}

	// --offline in remote mode prepares on the console and sends nothing
	n := fx.count()
	if r := cli(t, other, "--server", hs.URL, "--token", tok, "http", "--offline", fx.URL+"/echo"); r.code != 0 || fx.count() != n {
		t.Fatalf("remote offline: %d %s", r.code, r.stderr)
	}

	// a remote collection run streams its steps
	p := &service.Principal{UserID: user.ID, Username: "ci", Role: model.RoleOperator}
	coll, _ := s.SaveClientItem(p, 0, service.ItemInput{Kind: model.ItemCollection, Name: "Remote"})
	d := apiclient.Draft{Method: "GET", URL: fx.URL + "/echo", Checks: []apiclient.Check{{Kind: "status", Op: "equals", Value: "200"}}}
	if _, err := s.SaveClientItem(p, 0, service.ItemInput{Kind: model.ItemREST, Name: "ping", ParentID: &coll.ID, Request: &d}); err != nil {
		t.Fatal(err)
	}
	r = cli(t, other, "--server", hs.URL, "--token", tok, "collection", "run", "Remote")
	if r.code != 0 || !strings.Contains(r.stdout, "1 of 1 sent · 1 passed") {
		t.Fatalf("remote run: %d %q %s", r.code, r.stdout, r.stderr)
	}
}
