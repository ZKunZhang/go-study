package main

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync"
	"time"
)

// 每个服务由本进程创建，检查完就回收。结果按输入顺序存放。
func check(ctx context.Context, services ...http.Handler) []error {
	results := make([]error, len(services))
	var wg sync.WaitGroup
	slots := make(chan struct{}, 4)
	for i, h := range services {
		wg.Add(1)
		go func() {
			defer wg.Done()
			select {
			case slots <- struct{}{}:
				defer func() { <-slots }()
			case <-ctx.Done():
				results[i] = ctx.Err()
				return
			}
			s := httptest.NewServer(h)
			defer s.Close()
			req, err := http.NewRequestWithContext(ctx, http.MethodGet, s.URL+"/health", nil)
			if err != nil {
				results[i] = err
				return
			}
			resp, err := s.Client().Do(req)
			if err != nil {
				results[i] = err
				return
			}
			defer resp.Body.Close()
			if resp.StatusCode != http.StatusOK {
				results[i] = fmt.Errorf("健康检查失败，HTTP %d", resp.StatusCode)
			}
		}()
	}
	wg.Wait()
	return results
}
func status(code int) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(code) }
}
func main() {
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	for i, err := range check(ctx, status(200), status(503)) {
		if err != nil {
			fmt.Printf("服务 %d  %v\n", i+1, err)
		} else {
			fmt.Printf("服务 %d  正常\n", i+1)
		}
	}
}
