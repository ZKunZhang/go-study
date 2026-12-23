package main

import (
	"bytes"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"sync"
	"testing"
)

func upload(t *testing.T, client *http.Client, url string, offset int, data []byte) int {
	t.Helper()
	req, _ := http.NewRequest(http.MethodPut, url, bytes.NewReader(data))
	req.Header.Set("Upload-Offset", strconv.Itoa(offset))
	resp, err := client.Do(req)
	if err != nil {
		t.Error(err)
		return 0
	}
	defer resp.Body.Close()
	return resp.StatusCode
}

func TestResumeRangeAndRestart(t *testing.T) {
	dir := t.TempDir()
	s, err := NewStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(s)
	url := server.URL + "/objects/file"
	if got := upload(t, server.Client(), url, 0, []byte("abc")); got != 204 {
		t.Fatal(got)
	}
	if got := upload(t, server.Client(), url, 0, []byte("bad")); got != 409 {
		t.Fatal(got)
	}
	if got := upload(t, server.Client(), url, 3, make([]byte, (1<<20)+1)); got != 413 {
		t.Fatal(got)
	}
	server.Close()
	s, err = NewStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	server = httptest.NewServer(s)
	defer server.Close()
	url = server.URL + "/objects/file"
	if got := upload(t, server.Client(), url, 3, []byte("def")); got != 204 {
		t.Fatal(got)
	}
	req, _ := http.NewRequest("GET", url, nil)
	req.Header.Set("Range", "bytes=3-")
	resp, err := server.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(resp.Body)
	if err != nil || resp.StatusCode != 206 || string(data) != "def" {
		t.Fatalf("%d %q %v", resp.StatusCode, data, err)
	}
	resp2, err := server.Client().Head(url)
	if err != nil {
		t.Fatal(err)
	}
	resp2.Body.Close()
	if resp2.Header.Get("Upload-Offset") != "6" {
		t.Fatal(resp2.Header)
	}
}

func TestConcurrentOffsetAndValidation(t *testing.T) {
	s, err := NewStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(s)
	defer server.Close()
	var wg sync.WaitGroup
	results := make(chan int, 2)
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			results <- upload(t, server.Client(), server.URL+"/objects/a", 0, []byte("abc"))
		}()
	}
	wg.Wait()
	close(results)
	counts := map[int]int{}
	for status := range results {
		counts[status]++
	}
	if counts[204] != 1 || counts[409] != 1 {
		t.Fatal(counts)
	}
	for _, tc := range []struct {
		method, path string
		status       int
	}{{"GET", "/objects/missing", 404}, {"GET", "/objects/a.b", 400}, {"DELETE", "/objects/a", 405}, {"PUT", "/objects/a", 400}} {
		r := httptest.NewRecorder()
		s.ServeHTTP(r, httptest.NewRequest(tc.method, tc.path, nil))
		if r.Code != tc.status {
			t.Fatalf("%s %s status %d", tc.method, tc.path, r.Code)
		}
	}
}
