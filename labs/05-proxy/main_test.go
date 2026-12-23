package main

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestProxy(t *testing.T) {
	backend := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "POST" || r.URL.RequestURI() != "/item?q=1" {
			t.Errorf("bad forwarded request %s %s", r.Method, r.URL)
		}
		body, _ := io.ReadAll(r.Body)
		w.Header().Set("X-Upstream", "yes")
		w.WriteHeader(201)
		w.Write(body)
	}))
	defer backend.Close()
	h, err := NewProxy(backend.URL, time.Second)
	if err != nil {
		t.Fatal(err)
	}
	s := httptest.NewServer(h)
	defer s.Close()
	resp, err := s.Client().Post(s.URL+"/item?q=1", "text/plain", strings.NewReader("body"))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != 201 || string(b) != "body" || resp.Header.Get("X-Upstream") != "yes" {
		t.Fatal("response mismatch")
	}
}
func TestProxyErrors(t *testing.T) {
	if _, err := NewProxy("file:///tmp/a", time.Second); err == nil {
		t.Fatal("invalid scheme accepted")
	}
	backend := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { <-r.Context().Done() }))
	defer backend.Close()
	h, err := NewProxy(backend.URL, 10*time.Millisecond)
	if err != nil {
		t.Fatal(err)
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest("GET", "http://gateway/", nil))
	if w.Code != 502 {
		t.Fatal(w.Code)
	}
	backend.Close()
	w = httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest("GET", "http://gateway/", nil))
	if w.Code != 502 {
		t.Fatal(w.Code)
	}
}
