package main

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestDownload(t *testing.T) {
	for _, data := range [][]byte{nil, []byte("a"), bytes.Repeat([]byte("abcdef"), 1000)} {
		s := source(data)
		got, err := Download(context.Background(), s.Client(), s.URL, 7)
		s.Close()
		if err != nil || !bytes.Equal(got, data) {
			t.Fatalf("content mismatch %v", err)
		}
	}
}
func TestRangeRejected(t *testing.T) {
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("ETag", "\"demo-v1\"")
		w.Header().Set("Content-Length", "3")
		if r.Method == "GET" {
			w.Write([]byte("abc"))
		}
	}))
	defer s.Close()
	if _, err := Download(context.Background(), s.Client(), s.URL, 2); err == nil {
		t.Fatal("accepted full response for range")
	}
}
func TestDownloadCancellation(t *testing.T) {
	s := source([]byte("abc"))
	defer s.Close()
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := Download(ctx, s.Client(), s.URL, 2); err == nil {
		t.Fatal("expected cancellation")
	}
	if _, err := Download(context.Background(), s.Client(), s.URL, 0); err == nil {
		t.Fatal("accepted zero workers")
	}
}
func BenchmarkDownload(b *testing.B) {
	data := bytes.Repeat([]byte("x"), 1<<20)
	s := source(data)
	defer s.Close()
	b.SetBytes(int64(len(data)))
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := Download(context.Background(), s.Client(), s.URL, 4); err != nil {
			b.Fatal(err)
		}
	}
}

func TestChangedVersion(t *testing.T) {
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodHead {
			w.Header().Set("ETag", `"v1"`)
			w.Header().Set("Content-Length", "3")
			return
		}
		if r.Header.Get("If-Match") != `"v1"` {
			t.Error("missing version precondition")
		}
		w.WriteHeader(http.StatusPreconditionFailed)
	}))
	defer s.Close()
	if _, err := Download(context.Background(), s.Client(), s.URL, 2); err == nil {
		t.Fatal("accepted changed file")
	}
}
