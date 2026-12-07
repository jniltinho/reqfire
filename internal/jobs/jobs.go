// Package jobs runs the tests in the background: with Asynq on Redis (the container: a separate worker process)
// or inside the serving process (Windows, no Redis).
package jobs

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/hibiken/asynq"

	"github.com/jniltinho/reqfire/internal/config"
	"github.com/jniltinho/reqfire/internal/service"
)

// TaskRun executes one run.
const TaskRun = "run:execute"

// Inline is the in-process queue.
type Inline struct {
	ch chan uint
}

// NewInline starts n executors in this process; queued runs found at start are taken first.
func NewInline(ctx context.Context, s *service.Service, n int) *Inline {
	q := &Inline{ch: make(chan uint, 10000)}
	if n < 1 {
		n = 1
	}
	for i := 0; i < n; i++ {
		go func() {
			for {
				select {
				case <-ctx.Done():
					return
				case id := <-q.ch:
					if err := s.ExecuteRun(ctx, id); err != nil {
						slog.Error("run failed", "run", id, "err", err)
					}
				}
			}
		}()
	}
	for _, id := range s.Recover() {
		q.ch <- id
	}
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

// WorkerAlive is always true in-process.
func (q *Inline) WorkerAlive() (bool, error) { return true, nil }

// Redis is the Asynq queue.
type Redis struct {
	client    *asynq.Client
	inspector *asynq.Inspector
}

func redisOpt(cfg config.Config) asynq.RedisClientOpt {
	return asynq.RedisClientOpt{Addr: cfg.RedisAddr, Password: cfg.RedisPassword}
}

// NewRedis connects to Redis.
func NewRedis(cfg config.Config) *Redis {
	return &Redis{client: asynq.NewClient(redisOpt(cfg)), inspector: asynq.NewInspector(redisOpt(cfg))}
}

// Close releases the connections.
func (q *Redis) Close() {
	q.client.Close()
	q.inspector.Close()
}

// Enqueue adds a run (at most once per run id).
func (q *Redis) Enqueue(id uint) error {
	b, _ := json.Marshal(map[string]uint{"id": id})
	_, err := q.client.Enqueue(asynq.NewTask(TaskRun, b), asynq.MaxRetry(0), asynq.Timeout(26*time.Hour),
		asynq.TaskID(fmt.Sprintf("run-%d", id)), asynq.Retention(24*time.Hour))
	if errors.Is(err, asynq.ErrTaskIDConflict) {
		return nil
	}
	return err
}

// WorkerAlive tells whether a worker is connected to Redis.
func (q *Redis) WorkerAlive() (bool, error) {
	servers, err := q.inspector.Servers()
	if err != nil {
		return false, err
	}
	return len(servers) > 0, nil
}

// RunWorker consumes the Redis queue until ctx ends.
func RunWorker(ctx context.Context, cfg config.Config, s *service.Service) error {
	q := NewRedis(cfg)
	defer q.Close()
	s.Queue = q
	// runs left running by a dead worker are interrupted; queued ones lost by Redis are queued again
	for _, id := range s.Recover() {
		if err := q.Enqueue(id); err != nil {
			slog.Error("re-queue failed", "run", id, "err", err)
		}
	}
	srv := asynq.NewServer(redisOpt(cfg), asynq.Config{Concurrency: s.Settings().Limits.WorkerConcurrency,
		ShutdownTimeout: 10 * time.Second, Logger: quiet{}})
	mux := asynq.NewServeMux()
	mux.HandleFunc(TaskRun, func(tctx context.Context, t *asynq.Task) error {
		var p struct {
			ID uint `json:"id"`
		}
		if err := json.Unmarshal(t.Payload(), &p); err != nil {
			return fmt.Errorf("%v: %w", err, asynq.SkipRetry)
		}
		return s.ExecuteRun(tctx, p.ID)
	})
	go prune(ctx, s)
	if err := srv.Start(mux); err != nil {
		return err
	}
	slog.Info("worker started", "concurrency", s.Settings().Limits.WorkerConcurrency)
	<-ctx.Done()
	srv.Shutdown()
	return nil
}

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

// quiet keeps Asynq's own logging at warnings and errors.
type quiet struct{}

func (quiet) Debug(...any) {}
func (quiet) Info(...any)  {}
func (quiet) Warn(a ...any) {
	slog.Warn(fmt.Sprint(a...))
}
func (quiet) Error(a ...any) {
	slog.Error(fmt.Sprint(a...))
}
func (quiet) Fatal(a ...any) {
	slog.Error(fmt.Sprint(a...))
}
