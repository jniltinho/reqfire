package database

import (
	"path/filepath"
	"sync"
	"testing"

	"github.com/jniltinho/reqfire/internal/model"
)

// Two openers on an empty directory (web and worker starting together) both succeed and can write together.
func TestConcurrentOpen(t *testing.T) {
	path := filepath.Join(t.TempDir(), "x.db")
	var wg sync.WaitGroup
	errs := make(chan error, 2)
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			db, err := Open(path)
			if err != nil {
				errs <- err
				return
			}
			for j := 0; j < 50; j++ {
				if err := db.Create(&model.Event{Kind: "system", Action: "t"}).Error; err != nil {
					errs <- err
					return
				}
			}
		}(i)
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Fatal(err)
	}
	db, _ := Open(path)
	var n int64
	db.Model(&model.Event{}).Count(&n)
	if n != 100 {
		t.Fatalf("want 100 rows, got %d", n)
	}
}
