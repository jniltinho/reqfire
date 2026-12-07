package service

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jniltinho/reqfire/internal/config"
	"github.com/jniltinho/reqfire/internal/database"
	"github.com/jniltinho/reqfire/internal/model"
	"github.com/jniltinho/reqfire/internal/secret"
)

// An installation of the previous release (no API client tables) upgrades: the tables appear and one global
// environment is created, however often start-up runs.
func TestUpgradeCreatesClientTables(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "old.db")
	db, err := database.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	for _, m := range []any{&model.ClientItem{}, &model.ClientEnvironment{}, &model.ClientVariable{}, &model.ClientHistory{}, &model.ClientCookieSession{}} {
		if err := db.Migrator().DropTable(m); err != nil {
			t.Fatal(err)
		}
	}
	db.Create(&model.Scenario{Name: "old", Method: "GET", URL: "http://x"})
	sqlDB, _ := db.DB()
	sqlDB.Close()

	db, err = database.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	box, _ := secret.Load(filepath.Join(dir, "k"), true)
	s := New(db, box, cfgFor(dir), "cli")
	s.EnsureGlobalEnv()
	s.EnsureGlobalEnv()
	var n int64
	db.Model(&model.ClientEnvironment{}).Where("global = ?", true).Count(&n)
	if n != 1 {
		t.Fatalf("%d global environments", n)
	}
	db.Model(&model.Scenario{}).Count(&n)
	if n != 1 {
		t.Fatal("old data lost")
	}
}

// A database whose only sealed value is an API client variable refuses a missing key and a wrong key.
func TestKeyGuardCoversClientSecrets(t *testing.T) {
	dir := t.TempDir()
	db, err := database.Open(filepath.Join(dir, "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	keyPath := filepath.Join(dir, "k")
	box, err := OpenBox(db, keyPath)
	if err != nil {
		t.Fatal(err)
	}
	db.Create(&model.ClientVariable{EnvironmentID: 1, Name: "token", IsSecret: true, Secret: box.Seal("s3cr3t")})

	os.Rename(keyPath, keyPath+".bak")
	if _, err := OpenBox(db, keyPath); err == nil || !strings.Contains(err.Error(), "missing") {
		t.Fatalf("missing key must be refused: %v", err)
	}
	if _, err := os.Stat(keyPath); err == nil {
		t.Fatal("a new key was created")
	}
	other := filepath.Join(dir, "other")
	if _, err := secret.Load(other, true); err != nil {
		t.Fatal(err)
	}
	if _, err := OpenBox(db, other); err == nil || !strings.Contains(err.Error(), "does not open") {
		t.Fatalf("wrong key must be refused: %v", err)
	}
	os.Rename(keyPath+".bak", keyPath)
	if _, err := OpenBox(db, keyPath); err != nil {
		t.Fatal(err)
	}
}

func cfgFor(dir string) config.Config {
	cfg, _ := config.Load("")
	cfg.DataDir = dir
	return cfg
}
