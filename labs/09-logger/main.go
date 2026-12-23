// slog 负责 JSON 编码，RotateWriter 负责串行写入和按字节轮转。
package main

import (
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"sync"
)

var ErrTooLarge = errors.New("单条日志超过文件容量")

// 只保留一个备份 path.1，单个进程独占这些文件。
type RotateWriter struct {
	mu          sync.Mutex
	file        *os.File
	path        string
	size, limit int64
	closed      bool
}

func OpenWriter(path string, limit int64) (*RotateWriter, error) {
	if limit <= 0 {
		return nil, fmt.Errorf("容量必须大于零")
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0600)
	if err != nil {
		return nil, err
	}
	info, err := f.Stat()
	if err != nil {
		f.Close()
		return nil, err
	}
	return &RotateWriter{file: f, path: path, size: info.Size(), limit: limit}, nil
}

func (w *RotateWriter) Write(p []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.closed {
		return 0, os.ErrClosed
	}
	if int64(len(p)) > w.limit {
		return 0, ErrTooLarge
	}
	if w.size+int64(len(p)) > w.limit {
		if err := w.file.Close(); err != nil {
			w.closed = true
			return 0, err
		}
		// Rename 在 Unix 上原子替换备份。该教学案例面向 Unix。
		if err := os.Rename(w.path, w.path+".1"); err != nil {
			w.closed = true
			return 0, err
		}
		f, err := os.OpenFile(w.path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0600)
		if err != nil {
			w.closed = true
			return 0, err
		}
		w.file, w.size = f, 0
	}
	n, err := w.file.Write(p)
	w.size += int64(n)
	if err == nil && n != len(p) {
		err = io.ErrShortWrite
	}
	return n, err
}

func (w *RotateWriter) Close() error {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.closed {
		return nil
	}
	w.closed = true
	return w.file.Close()
}

func main() {
	dir, err := os.MkdirTemp("", "go-logger-")
	if err != nil {
		panic(err)
	}
	defer os.RemoveAll(dir)
	w, err := OpenWriter(filepath.Join(dir, "app.log"), 256)
	if err != nil {
		panic(err)
	}
	logger := slog.New(slog.NewJSONHandler(w, nil))
	for i := 0; i < 5; i++ {
		logger.Info("请求完成", "request_id", i, "status", 200)
	}
	if err := w.Close(); err != nil {
		panic(err)
	}
	files, err := os.ReadDir(dir)
	if err != nil {
		panic(err)
	}
	for _, file := range files {
		data, err := os.ReadFile(filepath.Join(dir, file.Name()))
		if err != nil {
			panic(err)
		}
		fmt.Printf("%s\n%s", file.Name(), data)
	}
}
