// 对象存储练习通过 Upload-Offset 追加分块，通过 HTTP Range 下载。
// 每个对象用一个文件保存，重启后通过文件大小恢复上传进度。
package main

import (
	"bytes"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
)

var objectKey = regexp.MustCompile(`^[a-zA-Z0-9_-]{1,80}$`)

type Store struct {
	dir string
	mu  sync.Mutex // 教学版用一把锁保证同一偏移的并发上传只有一次成功。
}

func NewStore(dir string) (*Store, error) {
	if err := os.MkdirAll(dir, 0700); err != nil {
		return nil, err
	}
	return &Store{dir: dir}, nil
}

func (s *Store) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	key := strings.TrimPrefix(r.URL.Path, "/objects/")
	if !strings.HasPrefix(r.URL.Path, "/objects/") || !objectKey.MatchString(key) {
		http.Error(w, "invalid object key", http.StatusBadRequest)
		return
	}
	if r.Method != http.MethodPut && r.Method != http.MethodGet && r.Method != http.MethodHead {
		w.Header().Set("Allow", "PUT, GET, HEAD")
		http.Error(w, "method", 405)
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	path := filepath.Join(s.dir, key)
	if r.Method != http.MethodPut {
		f, err := os.Open(path)
		if os.IsNotExist(err) {
			http.NotFound(w, r)
			return
		}
		if err != nil {
			http.Error(w, "open failed", 500)
			return
		}
		defer f.Close()
		info, err := f.Stat()
		if err != nil {
			http.Error(w, "stat failed", 500)
			return
		}
		w.Header().Set("Upload-Offset", strconv.FormatInt(info.Size(), 10))
		http.ServeContent(w, r, key, info.ModTime(), f)
		return
	}
	offset, err := strconv.ParseInt(r.Header.Get("Upload-Offset"), 10, 64)
	if err != nil || offset < 0 {
		http.Error(w, "invalid offset", 400)
		return
	}
	// 先完整接收一个有限大小的分块，失败时不改变已保存的内容。
	data, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 1<<20))
	if err != nil {
		http.Error(w, "chunk too large or incomplete", 413)
		return
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		http.Error(w, "open failed", 500)
		return
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		http.Error(w, "stat failed", 500)
		return
	}
	w.Header().Set("Upload-Offset", strconv.FormatInt(info.Size(), 10))
	if info.Size() != offset {
		http.Error(w, "offset conflict", 409)
		return
	}
	_, err = f.WriteAt(data, offset)
	if err == nil {
		err = f.Sync()
	}
	if err != nil {
		// 返回失败前回滚当前分块。生产系统还需要处理回滚失败和断电恢复。
		_ = f.Truncate(offset)
		http.Error(w, "write failed", 500)
		return
	}
	w.Header().Set("Upload-Offset", strconv.FormatInt(offset+int64(len(data)), 10))
	w.WriteHeader(http.StatusNoContent)
}

func main() {
	dir, err := os.MkdirTemp("", "object-demo-")
	if err != nil {
		log.Fatal(err)
	}
	defer os.RemoveAll(dir)
	s, err := NewStore(dir)
	if err != nil {
		log.Fatal(err)
	}
	server := httptest.NewServer(s)
	defer server.Close()
	client := server.Client()
	for i, chunk := range []string{"hello ", "Go"} {
		req, _ := http.NewRequest(http.MethodPut, server.URL+"/objects/demo", bytes.NewBufferString(chunk))
		req.Header.Set("Upload-Offset", strconv.Itoa(i*6))
		resp, err := client.Do(req)
		if err != nil {
			log.Fatal(err)
		}
		resp.Body.Close()
		if resp.StatusCode != 204 {
			log.Fatalf("upload status %d", resp.StatusCode)
		}
		fmt.Println("已上传，下一偏移", resp.Header.Get("Upload-Offset"))
	}
	req, _ := http.NewRequest(http.MethodGet, server.URL+"/objects/demo", nil)
	req.Header.Set("Range", "bytes=6-")
	resp, err := client.Do(req)
	if err != nil {
		log.Fatal(err)
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(resp.Body)
	if err != nil {
		log.Fatal(err)
	}
	fmt.Printf("断点下载 %d %q\n", resp.StatusCode, data)
}
