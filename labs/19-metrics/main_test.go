package main

import (
	"net/http/httptest"
	"strings"
	"testing"
)

func TestScrape(t *testing.T) {
	h := app()
	for _, tc := range []struct {
		path string
		code int
	}{{"/work", 400}, {"/work?item=abc", 204}, {"/work?item=xyz", 204}, {"/metrics", 200}, {"/metrics", 200}} {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest("GET", tc.path, nil))
		if w.Code != tc.code {
			t.Fatal(w.Code)
		}
		if tc.path == "/metrics" {
			for _, line := range []string{"work_requests_total{result=\"ok\"} 2", "work_requests_total{result=\"invalid\"} 1", "work_duration_seconds_count 3"} {
				if !strings.Contains(w.Body.String(), line+"\n") {
					t.Fatal(w.Body.String())
				}
			}
		}
	}
}
