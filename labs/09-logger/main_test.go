package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"sync"
	"testing"
)

func TestRotateAndReopen(t *testing.T) {
	path := filepath.Join(t.TempDir(), "app.log")
	w, err := OpenWriter(path, 8)
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range []string{"1234", "5678", "next"} {
		if _, err := w.Write([]byte(s)); err != nil {
			t.Fatal(err)
		}
	}
	if data, err := os.ReadFile(path + ".1"); err != nil || string(data) != "12345678" {
		t.Fatal(string(data), err)
	}
	if data, err := os.ReadFile(path); err != nil || string(data) != "next" {
		t.Fatal(string(data), err)
	}
	if _, err := w.Write(make([]byte, 9)); !errors.Is(err, ErrTooLarge) {
		t.Fatal(err)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := w.Write([]byte("x")); !errors.Is(err, os.ErrClosed) {
		t.Fatal(err)
	}
	w, err = OpenWriter(path, 8)
	if err != nil {
		t.Fatal(err)
	}
	defer w.Close()
	if _, err := w.Write([]byte("more!")); err != nil {
		t.Fatal(err)
	}
	if data, _ := os.ReadFile(path + ".1"); string(data) != "next" {
		t.Fatal(string(data))
	}
	if _, err := OpenWriter(path, 0); err == nil {
		t.Fatal("接受无效容量")
	}
	if _, err := OpenWriter(filepath.Join(path, "bad"), 8); err == nil {
		t.Fatal("接受无效目录")
	}
}

func TestStructuredConcurrent(t *testing.T) {
	path := filepath.Join(t.TempDir(), "app.log")
	w, err := OpenWriter(path, 1<<20)
	if err != nil {
		t.Fatal(err)
	}
	l := slog.New(slog.NewJSONHandler(w, nil))
	var wg sync.WaitGroup
	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func(id int) { defer wg.Done(); l.Info("完成", "id", id) }(i)
	}
	wg.Wait()
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	lines := bytes.Split(bytes.TrimSpace(data), []byte("\n"))
	if len(lines) != 20 {
		t.Fatal(len(lines))
	}
	seen := map[float64]bool{}
	for _, line := range lines {
		var record map[string]any
		if err := json.Unmarshal(line, &record); err != nil {
			t.Fatal(err)
		}
		if record["msg"] != "完成" || record["level"] != "INFO" {
			t.Fatal(record)
		}
		id, ok := record["id"].(float64)
		if !ok || seen[id] {
			t.Fatal(record)
		}
		seen[id] = true
	}
}
