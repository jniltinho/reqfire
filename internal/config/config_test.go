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
	if c.Queued() {
		t.Fatal("no redis means in-process")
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
