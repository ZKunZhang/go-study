package main

import (
	"fmt"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
)

// 统计固定字面量在日志中出现的次数，两种算法均按非重叠匹配。
func slow(s string) int { return len(regexp.MustCompile("ERROR").FindAllStringIndex(s, -1)) }
func fast(s string) int { return strings.Count(s, "ERROR") }
func service(count func(string) int) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		data, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 1<<20))
		if err != nil {
			http.Error(w, "读取失败或超过 1 MiB", http.StatusBadRequest)
			return
		}
		fmt.Fprintln(w, count(string(data)))
	}
}
func main() {
	s := httptest.NewServer(service(fast))
	defer s.Close()
	resp, err := s.Client().Post(s.URL, "text/plain", strings.NewReader("INFO start\nERROR read\nERROR write"))
	if err != nil {
		log.Fatal(err)
	}
	defer resp.Body.Close()
	var n int
	if _, err := fmt.Fscan(resp.Body, &n); err != nil {
		log.Fatal(err)
	}
	fmt.Println("ERROR 次数", n)
}
