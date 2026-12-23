// 并发 Range 下载。固定大小分片分别写入互不重叠的内存区域。
package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"time"
)

// Download 需要强 ETag 保证各分片属于同一文件版本。
func Download(ctx context.Context, client *http.Client, url string, workers int) ([]byte, error) {
	if workers < 1 || workers > 128 {
		return nil, errors.New("workers must be between 1 and 128")
	}
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodHead, url, nil)
	if err != nil {
		return nil, err
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	resp.Body.Close()
	size := resp.ContentLength
	if resp.StatusCode != http.StatusOK || size < 0 || size > 64<<20 {
		return nil, errors.New("HEAD failed or file exceeds 64 MiB limit")
	}
	etag := resp.Header.Get("ETag")
	if len(etag) < 2 || !strings.HasPrefix(etag, "\"") || !strings.HasSuffix(etag, "\"") {
		return nil, errors.New("source must provide a strong ETag")
	}
	out := make([]byte, size)
	if size == 0 {
		return out, nil
	}
	if int64(workers) > size {
		workers = int(size)
	}
	var wg sync.WaitGroup
	var first error
	var once sync.Once
	for i := 0; i < workers; i++ {
		start, end := size*int64(i)/int64(workers), size*int64(i+1)/int64(workers)-1
		wg.Add(1)
		go func() {
			defer wg.Done()
			err := func() error {
				r, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
				if err != nil {
					return err
				}
				r.Header.Set("Range", fmt.Sprintf("bytes=%d-%d", start, end))
				r.Header.Set("Accept-Encoding", "identity")
				r.Header.Set("If-Match", etag)
				response, err := client.Do(r)
				if err != nil {
					return err
				}
				defer response.Body.Close()
				want := fmt.Sprintf("bytes %d-%d/%d", start, end, size)
				if response.StatusCode != http.StatusPartialContent || response.Header.Get("Content-Range") != want {
					return errors.New("server returned invalid range")
				}
				if response.Header.Get("ETag") != etag {
					return errors.New("source version changed")
				}
				// 多读一个字节，防止服务端返回超长或截短的分片。
				chunk, err := io.ReadAll(io.LimitReader(response.Body, end-start+2))
				if err != nil {
					return err
				}
				if int64(len(chunk)) != end-start+1 {
					return io.ErrUnexpectedEOF
				}
				copy(out[start:end+1], chunk)
				return nil
			}()
			if err != nil {
				once.Do(func() { first = err; cancel() })
			}
		}()
	}
	wg.Wait()
	if first != nil {
		return nil, first
	}
	return out, nil
}
func source(data []byte) *httptest.Server {
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("ETag", "\"demo-v1\"")
		http.ServeContent(w, r, "demo.bin", time.Time{}, bytes.NewReader(data))
	}))
}
func main() {
	data := bytes.Repeat([]byte("Go 并发下载\n"), 1000)
	s := source(data)
	defer s.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	result, err := Download(ctx, s.Client(), s.URL, 4)
	if err != nil {
		panic(err)
	}
	f, err := os.CreateTemp("", "go-download-*.bin")
	if err != nil {
		panic(err)
	}
	name := f.Name()
	defer os.Remove(name)
	if _, err = f.Write(result); err != nil {
		f.Close()
		panic(err)
	}
	if err = f.Close(); err != nil {
		panic(err)
	}
	fmt.Printf("4 个 goroutine 下载 %d 字节，内容一致 %v，临时文件已写入并自动清理\n", len(result), bytes.Equal(data, result))
}
