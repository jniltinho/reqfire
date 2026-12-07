package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestPrecedence(t *testing.T) {
	dir := t.TempDir()
	f := filepath.Join(dir, "c.toml")
	os.WriteFile(f, []byte("addr = \"0.0.0.0:9000\"\ndata_dir = \"/x\"\n"), 0o600)
	t.Setenv(Prefix+"ADDR", "127.0.0.1:7000")
	c, err := Load(f)
	if err != nil {
		t.Fatal(err)
	}
	if c.Addr != "127.0.0.1:7000" || c.DataDir != "/x" || c.SecretKeyFile != filepath.Join("/x", "reqfire.key") {
		t.Fatalf("got %+v", c)
	}
	if len(c.Retired()) != 0 {
		t.Fatalf("nothing retired is set: %v", c.Retired())
	}
}

// A configuration of an earlier version (Redis) still loads; its Redis settings are reported, not used.
func TestRetiredRedis(t *testing.T) {
	f := filepath.Join(t.TempDir(), "c.toml")
	os.WriteFile(f, []byte("redis_addr = \"127.0.0.1:6379\"\n"), 0o600)
	t.Setenv(Prefix+"REDIS_PASSWORD", "x")
	c, err := Load(f)
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(c.Retired(), ","); !strings.Contains(got, "redis_addr") || !strings.Contains(got, "redis_password") {
		t.Fatalf("retired = %q", got)
	}
}

// The data directory: the configured one, else ./data where it exists, else the user's own folder.
func TestDataDir(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	t.Setenv("HOME", "/home/u")
	t.Setenv("XDG_DATA_HOME", "")
	if c, _ := Load(""); c.DataDir != "/home/u/.local/share/reqfire" {
		t.Fatalf("nothing configured, no ./data: %q", c.DataDir)
	}
	os.Mkdir(filepath.Join(dir, "data"), 0o700)
	if c, _ := Load(""); c.DataDir != "data" || c.DBPath() != filepath.Join("data", "reqfire.db") {
		t.Fatalf("with ./data: %q", c.DataDir)
	}
	t.Setenv(Prefix+"DATA_DIR", "/srv/x")
	if c, _ := Load(""); c.DataDir != "/srv/x" {
		t.Fatalf("configured: %q", c.DataDir)
	}
}

func TestUserDataDir(t *testing.T) {
	env := func(m map[string]string) func(string) string { return func(k string) string { return m[k] } }
	for _, c := range []struct {
		goos string
		env  map[string]string
		home string
		want string
	}{
		{"linux", nil, "/home/u", "/home/u/.local/share/reqfire"},
		{"linux", map[string]string{"XDG_DATA_HOME": "/x/data"}, "/home/u", "/x/data/reqfire"},
		{"linux", map[string]string{"XDG_DATA_HOME": "relative"}, "/home/u", "/home/u/.local/share/reqfire"},
		{"freebsd", nil, "/home/u", "/home/u/.local/share/reqfire"},
		{"windows", map[string]string{"LocalAppData": `C:\Users\u\AppData\Local`}, `C:\Users\u`, filepath.Join(`C:\Users\u\AppData\Local`, "reqfire")},
		{"windows", nil, `C:\Users\u`, filepath.Join(`C:\Users\u`, "AppData", "Local", "reqfire")},
		{"darwin", nil, "/Users/u", "/Users/u/Library/Application Support/reqfire"},
		{"linux", nil, "", ""},
	} {
		if got := userDataDir(c.goos, env(c.env), c.home); got != c.want {
			t.Errorf("%s %v home %q: got %q, want %q", c.goos, c.env, c.home, got, c.want)
		}
	}
}

func TestUnknownKey(t *testing.T) {
	f := filepath.Join(t.TempDir(), "c.toml")
	os.WriteFile(f, []byte("nope = 1\n"), 0o600)
	if _, err := Load(f); err == nil || !strings.Contains(err.Error(), "unknown key") {
		t.Fatalf("want unknown key, got %v", err)
	}
}

func TestPublicURL(t *testing.T) {
	t.Setenv(Prefix+"PUBLIC_URL", "HTTPS://Console.Example.org:8443/")
	c, err := Load("")
	if err != nil || c.PublicURL != "https://console.example.org:8443" {
		t.Fatalf("%v %q", err, c.PublicURL)
	}
	t.Setenv(Prefix+"PUBLIC_URL", "ftp://x/y")
	if _, err := Load(""); err == nil {
		t.Fatal("bad public_url accepted")
	}
}
