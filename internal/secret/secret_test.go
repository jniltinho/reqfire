package secret

import (
	"os"
	"path/filepath"
	"testing"
)

func TestBox(t *testing.T) {
	dir := t.TempDir()
	k := filepath.Join(dir, "k")
	if _, err := Load(k, false); err == nil {
		t.Fatal("a missing key must not be created when secrets exist")
	}
	b, err := Load(k, true)
	if err != nil {
		t.Fatal(err)
	}
	if st, _ := os.Stat(k); st.Mode().Perm() != 0o600 {
		t.Fatalf("key mode %v", st.Mode())
	}
	c := b.Seal("s3cr3t")
	if got, err := b.Open(c); err != nil || got != "s3cr3t" {
		t.Fatalf("round trip: %q %v", got, err)
	}
	if b.Seal("") != nil {
		t.Fatal("empty stays empty")
	}
	other, _ := Load(filepath.Join(dir, "k2"), true)
	if _, err := other.Open(c); err == nil {
		t.Fatal("another key must not open the secret")
	}
}
