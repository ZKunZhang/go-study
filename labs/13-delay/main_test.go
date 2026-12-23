package main

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"testing"
	"time"
)

func TestOrderAndDue(t *testing.T) {
	q := NewQueue()
	defer q.Close()
	due := time.Now().Add(10 * time.Millisecond)
	for _, id := range []string{"first", "second"} {
		if err := q.Push(id, due); err != nil {
			t.Fatal(err)
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	for _, want := range []string{"first", "second"} {
		job, err := q.Pop(ctx)
		if err != nil || job.ID != want {
			t.Fatalf("%v %v", job, err)
		}
		if time.Now().Before(due) {
			t.Fatal("delivered early")
		}
	}
}
func TestWakeForEarlierJob(t *testing.T) {
	q := NewQueue()
	defer q.Close()
	if err := q.Push("late", time.Now().Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	result := make(chan Job, 1)
	errs := make(chan error, 1)
	go func() { j, e := q.Pop(ctx); result <- j; errs <- e }()
	if err := q.Push("early", time.Now()); err != nil {
		t.Fatal(err)
	}
	if job := <-result; job.ID != "early" {
		t.Fatal(job)
	}
	if err := <-errs; err != nil {
		t.Fatal(err)
	}
}
func TestCancellationAndClose(t *testing.T) {
	q := NewQueue()
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := q.Pop(ctx); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	q.Close()
	q.Close()
	if err := q.Push("x", time.Now()); !errors.Is(err, ErrClosed) {
		t.Fatal(err)
	}
	if _, err := q.Pop(context.Background()); !errors.Is(err, ErrClosed) {
		t.Fatal(err)
	}
}
func TestConcurrentDelivery(t *testing.T) {
	q := NewQueue()
	defer q.Close()
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	const count = 100
	var wg sync.WaitGroup
	out := make(chan string, count)
	for i := 0; i < 4; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < count/4; j++ {
				job, err := q.Pop(ctx)
				if err != nil {
					t.Error(err)
					return
				}
				out <- job.ID
			}
		}()
	}
	for i := 0; i < count; i++ {
		if err := q.Push(fmt.Sprint(i), time.Now()); err != nil {
			t.Fatal(err)
		}
	}
	wg.Wait()
	close(out)
	seen := map[string]bool{}
	for id := range out {
		if seen[id] {
			t.Fatal("duplicate", id)
		}
		seen[id] = true
	}
	if len(seen) != count {
		t.Fatal(len(seen))
	}
}
