package ai

import (
	"context"
	"sync"
	"time"
)

type limits struct {
	mu       sync.Mutex
	next     time.Time
	day      string
	used     int
	interval time.Duration
	daily    int
}

func (l *limits) acquire(ctx context.Context) error {
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		l.mu.Lock()
		now := time.Now()
		if day := now.UTC().Format(time.DateOnly); day != l.day {
			l.day, l.used = day, 0
		}
		if l.used >= l.daily {
			l.mu.Unlock()
			return ErrQuota
		}
		delay := l.next.Sub(now)
		if delay <= 0 {
			l.used++
			l.next = now.Add(l.interval)
			l.mu.Unlock()
			return nil
		}
		l.mu.Unlock()
		if err := wait(ctx, delay); err != nil {
			return err
		}
	}
}

func wait(ctx context.Context, delay time.Duration) error {
	timer := time.NewTimer(delay)
	defer timer.Stop()
	select {
	case <-timer.C:
		return ctx.Err()
	case <-ctx.Done():
		return ctx.Err()
	}
}
