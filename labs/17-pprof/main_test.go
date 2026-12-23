package main

import (
	"net/http/httptest"
	"strings"
	"testing"
)

func TestCount(t *testing.T) {
	for _, count := range []func(string) int{slow, fast} {
		for s, want := range map[string]int{"": 0, "error": 0, "ERRORERROR": 2, "中文ERROR!": 1} {
			if count(s) != want {
				t.Fatal(s)
			}
		}
		w := httptest.NewRecorder()
		service(count)(w, httptest.NewRequest("POST", "/", strings.NewReader(strings.Repeat("x", 1<<20+1))))
		if w.Code != 400 {
			t.Fatal(w.Code)
		}
	}
}
func BenchmarkHTTP(b *testing.B) {
	body := strings.Repeat("INFO ok\nERROR timeout\n", 128)
	for _, tc := range []struct {
		name  string
		count func(string) int
	}{{"Regexp", slow}, {"Count", fast}} {
		b.Run(tc.name, func(b *testing.B) {
			h := service(tc.count)
			b.ReportAllocs()
			b.RunParallel(func(pb *testing.PB) {
				for pb.Next() {
					w := httptest.NewRecorder()
					h(w, httptest.NewRequest("POST", "/", strings.NewReader(body)))
					if w.Code != 200 || w.Body.String() != "128\n" {
						b.Error("响应错误")
						return
					}
				}
			})
		})
	}
}
