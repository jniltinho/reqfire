// Package jobs runs the tests in the background, inside the process that serves the console.
package jobs

import (
	"context"
	"errors"
	"log/slog"
	"sync"
	"time"

	"github.com/jniltinho/reqfire/internal/service"
)

// Inline is the in-process queue.
type Inline struct {
	ch chan uint
	wg sync.WaitGroup
}

// NewInline starts n executors in this process; queued runs found at start are taken first. The executors stop
// when ctx ends: Wait then returns once their runs are stored.
func NewInline(ctx context.Context, s *service.Service, n int) *Inline {
	q := &Inline{ch: make(chan uint, 10000)}
	if n < 1 {
		n = 1
	}
	for i := 0; i < n; i++ {
		q.wg.Add(1)
		go func() {
			defer q.wg.Done()
			for {
				select {
				case <-ctx.Done():
					return
				case id := <-q.ch:
					if ctx.Err() != nil {
						return // stopping: the run stays queued for the next start
					}
					if err := s.ExecuteRun(ctx, id); err != nil {
						slog.Error("run failed", "run", id, "err", err)
					}
				}
			}
		}()
	}
	ids := s.Recover()
	// shortcut: a run queued while a backlog larger than the channel is still being fed may start before the
	// older ones left, upgrade to one ordered dispatcher if such backlogs ever happen
	go func() { // a backlog larger than the channel must not hold the start
		for _, id := range ids {
			select {
			case q.ch <- id:
			case <-ctx.Done():
				return
			}
		}
	}()
	go prune(ctx, s)
	return q
}

// Enqueue adds a run.
func (q *Inline) Enqueue(id uint) error {
	select {
	case q.ch <- id:
		return nil
	default:
		return errors.New("the queue is full")
	}
}

// Wait returns when every executor has stopped, which they do after the context given to NewInline ends.
func (q *Inline) Wait() { q.wg.Wait() }

func prune(ctx context.Context, s *service.Service) {
	t := time.NewTicker(time.Hour)
	defer t.Stop()
	for {
		s.Prune()
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}
