package main

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"time"
)

func TestCancellationWaitsForJob(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	started, exited := make(chan struct{}), make(chan struct{})
	done := make(chan error, 1)
	go func() {
		done <- Run(ctx, []Job{{"blocking", time.Millisecond, func(ctx context.Context) error { close(started); <-ctx.Done(); close(exited); return ctx.Err() }}}, 1, nil)
	}()
	select {
	case <-started:
	case <-time.After(time.Second):
		t.Fatal("任务未开始")
	}
	cancel()
	select {
	case err := <-done:
		if !errors.Is(err, context.Canceled) {
			t.Fatal(err)
		}
	case <-time.After(time.Second):
		t.Fatal("未退出")
	}
	select {
	case <-exited:
	default:
		t.Fatal("未等待任务退出")
	}
}

func TestErrorPanicAndNoOverlap(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	var active, max, runs atomic.Int32
	reports := 0
	jobs := []Job{{"failed", time.Millisecond, func(context.Context) error { return errors.New("failed") }}, {"panic", time.Millisecond, func(context.Context) error { panic("boom") }}, {"slow", time.Millisecond, func(ctx context.Context) error {
		runs.Add(1)
		n := active.Add(1)
		if n > 1 {
			max.Store(n)
		}
		defer active.Add(-1)
		select {
		case <-time.After(5 * time.Millisecond):
		case <-ctx.Done():
		}
		return nil
	}}}
	seen := map[string]bool{}
	err := Run(ctx, jobs, 2, func(name string, err error) {
		if err == nil {
			t.Error("丢失错误")
		}
		seen[name] = true
		reports++
		if seen["failed"] && seen["panic"] && reports >= 10 && runs.Load() >= 2 {
			cancel()
		}
	})
	if !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	if max.Load() != 0 {
		t.Fatal("任务重叠")
	}
	if !seen["failed"] || !seen["panic"] {
		t.Fatal(seen)
	}
}

func TestConcurrencyLimit(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	started := make(chan string, 8)
	jobs := make([]Job, 0, 4)
	for _, name := range []string{"a", "b", "c", "d"} {
		name := name
		jobs = append(jobs, Job{name, time.Millisecond, func(ctx context.Context) error {
			started <- name
			<-ctx.Done()
			return nil
		}})
	}
	done := make(chan error, 1)
	go func() { done <- Run(ctx, jobs, 2, nil) }()
	for i := 0; i < 2; i++ {
		select {
		case <-started:
		case <-time.After(time.Second):
			t.Fatal("任务未并发启动")
		}
	}
	// 已占满槽位后，后续触发必须跳过。
	select {
	case name := <-started:
		t.Fatalf("超过并发上限 %s", name)
	case <-time.After(15 * time.Millisecond):
	}
	cancel()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("未退出")
	}
}

func TestInvalidJobs(t *testing.T) {
	job := Job{"x", time.Second, func(context.Context) error { return nil }}
	for _, tc := range []struct {
		jobs    []Job
		workers int
	}{{nil, 0}, {[]Job{{}}, 1}, {[]Job{job, job}, 1}} {
		if Run(context.Background(), tc.jobs, tc.workers, nil) == nil {
			t.Fatal("接受无效配置")
		}
	}
}
