package main

import (
	"context"
	"errors"
	"net"
	"testing"
	"time"
)

func TestPool(t *testing.T) {
	a, b := net.Pipe()
	defer b.Close()
	p, err := NewPool(context.Background(), 1, func(context.Context) (net.Conn, error) { return a, nil })
	if err != nil {
		t.Fatal(err)
	}
	l, err := p.Acquire(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Millisecond)
	defer cancel()
	if _, err = p.Acquire(ctx); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatal(err)
	}
	l.Release()
	l.Release()
	l2, err := p.Acquire(context.Background())
	if err != nil || l2.Conn != a {
		t.Fatal("reuse failed", err)
	}
	p.Close()
	l2.Release()
	p.Close()
	if _, err = p.Acquire(context.Background()); !errors.Is(err, ErrClosed) {
		t.Fatal(err)
	}
	if _, err = a.Write([]byte("x")); err == nil {
		t.Fatal("borrowed connection was not closed on release")
	}
}
func TestFailedConstruction(t *testing.T) {
	a, b := net.Pipe()
	defer b.Close()
	calls := 0
	_, err := NewPool(context.Background(), 2, func(context.Context) (net.Conn, error) {
		calls++
		if calls == 1 {
			return a, nil
		}
		return nil, errors.New("dial")
	})
	if err == nil {
		t.Fatal("expected dial error")
	}
	if _, err = a.Write(nil); err == nil {
		t.Fatal("partial connection leaked")
	}
	if _, err = NewPool(context.Background(), 0, nil); err == nil {
		t.Fatal("expected invalid size")
	}
}
