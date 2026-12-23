package main

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"testing"
	"time"
)

func TestCheck(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	got := check(ctx, status(200), status(503))
	if got[0] != nil || got[1] == nil || !strings.Contains(got[1].Error(), "503") {
		t.Fatal(got)
	}
	ctx2, stop := context.WithTimeout(ctx, 50*time.Millisecond)
	defer stop()
	slow := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { <-r.Context().Done() })
	if err := check(ctx2, slow)[0]; !errors.Is(err, context.DeadlineExceeded) {
		t.Fatal(err)
	}
}
