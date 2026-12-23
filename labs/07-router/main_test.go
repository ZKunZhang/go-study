package main

import (
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"
)

func TestRouter(t *testing.T) {
	var order []int
	wrap := func(n int) Middleware {
		return func(next http.Handler) http.Handler {
			return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				order = append(order, n)
				next.ServeHTTP(w, r)
				order = append(order, -n)
			})
		}
	}
	r := &Router{middleware: []Middleware{wrap(1), wrap(2)}}
	h := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if Param(r, "id") != "42" {
			t.Error("参数未提取")
		}
		w.WriteHeader(http.StatusCreated)
	})
	if err := r.Handle("GET", "/items/:id", h); err != nil {
		t.Fatal(err)
	}
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest("GET", "/items/42", nil))
	if w.Code != 201 || !reflect.DeepEqual(order, []int{1, 2, -2, -1}) {
		t.Fatalf("%d %v", w.Code, order)
	}
	for _, tc := range []struct {
		method, path string
		code         int
	}{{"POST", "/items/42", 405}, {"GET", "/unknown", 404}, {"GET", "/items/", 404}} {
		w := httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest(tc.method, tc.path, nil))
		if w.Code != tc.code {
			t.Errorf("%s %s = %d", tc.method, tc.path, w.Code)
		}
		if tc.code == 405 && w.Header().Get("Allow") != "GET" {
			t.Error("缺少 Allow")
		}
	}
	if r.Handle("GET", "/items/:id", h) == nil || r.Handle("GET", "bad", h) == nil {
		t.Fatal("无效注册通过")
	}
}
