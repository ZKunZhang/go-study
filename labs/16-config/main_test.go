package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

func center(t *testing.T, name string, primary bool) *Center {
	t.Helper()
	c, err := NewCenter(filepath.Join(t.TempDir(), name), "secret", primary)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func request(c *Center, method, path, body, version string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, path, strings.NewReader(body))
	r.Header.Set("Authorization", "Bearer secret")
	r.Header.Set("If-Match", version)
	w := httptest.NewRecorder()
	c.ServeHTTP(w, r)
	return w
}

func TestVersionReplicationAndRestart(t *testing.T) {
	p := center(t, "primary.json", true)
	r := center(t, "replica.json", false)
	server := httptest.NewServer(p)
	defer server.Close()
	if w := request(p, "PUT", "/config/color", `"blue"`, "0"); w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	if w := request(p, "PUT", "/config/color", `"red"`, "0"); w.Code != 409 {
		t.Fatal(w.Code)
	}
	if err := r.Sync(context.Background(), server.Client(), server.URL); err != nil {
		t.Fatal(err)
	}
	w := request(r, "GET", "/snapshot", "", "")
	var got Snapshot
	if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if got.Version != 1 || got.Values["color"] != "blue" {
		t.Fatal(got)
	}
	restarted, err := NewCenter(r.file, "secret", false)
	if err != nil {
		t.Fatal(err)
	}
	if w := request(restarted, "GET", "/snapshot", "", ""); !strings.Contains(w.Body.String(), `"blue"`) {
		t.Fatal(w.Body.String())
	}
	if w := request(r, "PUT", "/config/color", `"red"`, "1"); w.Code != 403 {
		t.Fatal(w.Code)
	}
	// 主节点重启后仍需基于当前版本修改。
	restarted, err = NewCenter(p.file, "secret", true)
	if err != nil {
		t.Fatal(err)
	}
	if w := request(restarted, "PUT", "/config/color", `"red"`, "1"); w.Code != 200 {
		t.Fatal(w.Code)
	}
}

func TestWatchUpdateAndCancel(t *testing.T) {
	c := center(t, "primary.json", true)
	server := httptest.NewServer(c)
	defer server.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	result := make(chan error, 1)
	go func() {
		req, _ := http.NewRequestWithContext(ctx, "GET", server.URL+"/watch?after=0", nil)
		req.Header.Set("Authorization", "Bearer secret")
		resp, err := server.Client().Do(req)
		if err == nil {
			defer resp.Body.Close()
			var s Snapshot
			err = json.NewDecoder(resp.Body).Decode(&s)
			if err == nil && (s.Version != 1 || s.Values["key"] != "value") {
				err = &snapshotError{}
			}
		}
		result <- err
	}()
	if w := request(c, "PUT", "/config/key", `"value"`, "0"); w.Code != 200 {
		t.Fatal(w.Code)
	}
	if err := <-result; err != nil {
		t.Fatal(err)
	}
	canceled, stop := context.WithCancel(context.Background())
	stop()
	req := httptest.NewRequest("GET", "/watch?after=1", nil).WithContext(canceled)
	req.Header.Set("Authorization", "Bearer secret")
	done := make(chan struct{})
	go func() { c.ServeHTTP(httptest.NewRecorder(), req); close(done) }()
	select {
	case <-done:
	case <-ctx.Done():
		t.Fatal("watch did not cancel")
	}
}

type snapshotError struct{}

func (*snapshotError) Error() string { return "unexpected watch snapshot" }

func TestErrorsDoNotMutateState(t *testing.T) {
	c := center(t, "primary.json", true)
	for _, tc := range []struct {
		method, path, body, version string
		status                      int
	}{
		{"PUT", "/config/key", `"v"`, "", 400},
		{"PUT", "/config/key", `42`, "0", 400},
		{"PUT", "/config/key", `"v" "extra"`, "0", 400},
		{"PUT", "/config/", `"v"`, "0", 400},
		{"GET", "/watch?after=1", "", "", 409},
		{"GET", "/watch?after=bad", "", "", 400},
	} {
		if w := request(c, tc.method, tc.path, tc.body, tc.version); w.Code != tc.status {
			t.Fatalf("%+v got %d", tc, w.Code)
		}
	}
	w := httptest.NewRecorder()
	c.ServeHTTP(w, httptest.NewRequest("GET", "/snapshot", nil))
	if w.Code != 401 {
		t.Fatal(w.Code)
	}
	c.file = filepath.Join(t.TempDir(), "missing", "config.json")
	if w := request(c, "PUT", "/config/key", `"v"`, "0"); w.Code != 500 {
		t.Fatal(w.Code)
	}
	if c.state.Version != 0 || len(c.state.Values) != 0 {
		t.Fatal(c.state)
	}
	r := center(t, "replica.json", false)
	bad := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Write([]byte(`{"version":1,"values":null}`)) }))
	defer bad.Close()
	if err := r.Sync(context.Background(), bad.Client(), bad.URL); err == nil {
		t.Fatal("accepted invalid snapshot")
	}
	if r.state.Version != 0 {
		t.Fatal(r.state)
	}
	if _, err := NewCenter(filepath.Join(t.TempDir(), "x"), "", true); err == nil {
		t.Fatal("empty token accepted")
	}
}

func TestConcurrentCASAndStaleReplica(t *testing.T) {
	c := center(t, "primary.json", true)
	var wg sync.WaitGroup
	results := make(chan int, 2)
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			results <- request(c, "PUT", "/config/key", `"value"`, "0").Code
		}()
	}
	wg.Wait()
	close(results)
	counts := map[int]int{}
	for status := range results {
		counts[status]++
	}
	if counts[200] != 1 || counts[409] != 1 {
		t.Fatal(counts)
	}
	r := center(t, "replica.json", false)
	server := httptest.NewServer(c)
	defer server.Close()
	if err := r.Sync(context.Background(), server.Client(), server.URL); err != nil {
		t.Fatal(err)
	}
	old := center(t, "old.json", true)
	oldServer := httptest.NewServer(old)
	defer oldServer.Close()
	if err := r.Sync(context.Background(), oldServer.Client(), oldServer.URL); err == nil {
		t.Fatal("accepted stale snapshot")
	}
	if r.state.Version != 1 {
		t.Fatal(r.state)
	}
}

func TestSnapshotLimit(t *testing.T) {
	p := center(t, "primary", true)
	// 构造填充数据，使本次成功写入的 JSON 快照正文恰好为 1 MiB。
	p.state.Values["padding"] = ""
	p.state.Values["k"] = ""
	raw, err := json.Marshal(p.state)
	if err != nil {
		t.Fatal(err)
	}
	p.state.Values["padding"] = strings.Repeat("a", (1<<20)-len(raw))
	if w := request(p, "PUT", "/config/k", `""`, "0"); w.Code != 200 {
		t.Fatal(w.Code)
	}
	if w := request(p, "PUT", "/config/k", `"x"`, "1"); w.Code != 413 {
		t.Fatal(w.Code)
	}
	server := httptest.NewServer(p)
	defer server.Close()
	r := center(t, "replica", false)
	if err := r.Sync(context.Background(), server.Client(), server.URL); err != nil {
		t.Fatal(err)
	}
	if r.state.Version != 1 || r.state.Values["padding"] != p.state.Values["padding"] {
		t.Fatal("快照不同步")
	}
}
func TestRejectNull(t *testing.T) {
	p := center(t, "primary", true)
	if w := request(p, "PUT", "/config/k", `"ok"`, "0"); w.Code != 200 {
		t.Fatal(w.Code)
	}
	if w := request(p, "PUT", "/config/k", "null", "1"); w.Code != 400 {
		t.Fatal(w.Code)
	}
	restored, err := NewCenter(p.file, "secret", true)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []*Center{p, restored} {
		if c.state.Version != 1 || c.state.Values["k"] != "ok" {
			t.Fatal(c.state)
		}
	}
}
