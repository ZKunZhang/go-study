package main

import (
	"context"
	"strings"
	"testing"
	"time"
)

func TestExit(t *testing.T) {
	if stack := diagnose(); !strings.Contains(stack, "chan send") || snapshot() != "" {
		t.Fatal(stack)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	out := make(chan int)
	done := make(chan struct{})
	go func() { defer close(done); produce(ctx, out); produce(ctx, out) }()
	if <-out != 42 {
		t.Fatal("值错误")
	}
	cancel()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("取消后仍阻塞")
	}
}
