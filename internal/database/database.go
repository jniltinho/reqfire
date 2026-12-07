// Package database opens the application's SQLite file.
package database

import (
	"os"
	"path/filepath"

	"github.com/gofrs/flock"
	"github.com/libtnb/sqlite" // GORM dialect over modernc.org/sqlite: pure Go, no C compiler
	"gorm.io/gorm"
	"gorm.io/gorm/logger"

	"github.com/jniltinho/reqfire/internal/model"
)

// Open creates or upgrades the schema. WAL and a busy timeout let the web process, the worker and the CLI write
// together.
func Open(path string) (*gorm.DB, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return nil, err
	}
	unlock, err := Lock(filepath.Dir(path))
	if err != nil {
		return nil, err
	}
	defer unlock()
	dsn := "file:" + filepath.ToSlash(path) + "?_pragma=busy_timeout(10000)&_pragma=journal_mode(WAL)&_pragma=synchronous(NORMAL)&_pragma=foreign_keys(1)&_txlock=immediate"
	db, err := gorm.Open(sqlite.Open(dsn), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	if err != nil {
		return nil, err
	}
	sqlDB, err := db.DB()
	if err != nil {
		return nil, err
	}
	_ = os.Chmod(path, 0o600)
	sqlDB.SetMaxOpenConns(1)
	if err := db.AutoMigrate(model.All()...); err != nil {
		return nil, err
	}
	return db, nil
}

// Lock takes an exclusive lock on dir (start-up work shared by the processes) and returns its release. It works
// on Linux and Windows.
func Lock(dir string) (func(), error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	l := flock.New(filepath.Join(dir, ".lock"))
	if err := l.Lock(); err != nil {
		return nil, err
	}
	return func() { _ = l.Unlock() }, nil
}
