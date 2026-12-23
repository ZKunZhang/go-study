// 配置中心练习采用单主写入、从节点主动拉取快照，以及带版本的长轮询订阅。
// 没有自动选主。跨节点传播是最终一致的，Sync 成功后从节点可读到该快照。
package main

import (
	"bytes"
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
)

const maxSnapshot = 1 << 20

var errSnapshotSize = errors.New("snapshot exceeds 1 MiB")

type Snapshot struct {
	Version uint64            `json:"version"`
	Values  map[string]string `json:"values"`
}

type Center struct {
	mu          sync.Mutex
	state       Snapshot
	changed     chan struct{}
	file, token string
	primary     bool
}

func NewCenter(file, token string, primary bool) (*Center, error) {
	if token == "" {
		return nil, errors.New("token is required")
	}
	c := &Center{state: Snapshot{Values: map[string]string{}}, changed: make(chan struct{}), file: file, token: token, primary: primary}
	data, err := os.ReadFile(file)
	if err == nil {
		if err = json.Unmarshal(data, &c.state); err != nil {
			return nil, err
		}
		if c.state.Values == nil {
			return nil, errors.New("invalid snapshot")
		}
	} else if !os.IsNotExist(err) {
		return nil, err
	}
	return c, nil
}

func clone(s Snapshot) Snapshot {
	next := Snapshot{Version: s.Version, Values: make(map[string]string, len(s.Values))}
	for k, v := range s.Values {
		next.Values[k] = v
	}
	return next
}

// 调用者持锁。先用临时文件原子替换持久化文件，再发布新版本。
func (c *Center) save(next Snapshot) error {
	data, err := json.Marshal(next)
	if err != nil {
		return err
	}
	if len(data) > maxSnapshot {
		return errSnapshotSize
	}
	f, err := os.CreateTemp(filepath.Dir(c.file), ".config-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	if _, err = f.Write(data); err == nil {
		err = f.Sync()
	}
	closeErr := f.Close()
	if err == nil {
		err = closeErr
	}
	if err == nil {
		err = os.Rename(f.Name(), c.file)
	}
	if err != nil {
		return err
	}
	c.state = clone(next)
	close(c.changed)
	c.changed = make(chan struct{})
	return nil
}

func (c *Center) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if subtle.ConstantTimeCompare([]byte(r.Header.Get("Authorization")), []byte("Bearer "+c.token)) != 1 {
		http.Error(w, "unauthorized", 401)
		return
	}
	if r.Method == http.MethodGet && (r.URL.Path == "/snapshot" || r.URL.Path == "/watch") {
		var after uint64
		if r.URL.Path == "/watch" {
			var err error
			after, err = strconv.ParseUint(r.URL.Query().Get("after"), 10, 64)
			if err != nil {
				http.Error(w, "invalid version", 400)
				return
			}
		}
		c.mu.Lock()
		for r.URL.Path == "/watch" && c.state.Version <= after {
			if after > c.state.Version {
				c.mu.Unlock()
				http.Error(w, "future version", 409)
				return
			}
			ch := c.changed
			c.mu.Unlock()
			select {
			case <-r.Context().Done():
				return
			case <-ch:
			}
			c.mu.Lock()
		}
		state := clone(c.state)
		c.mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		data, err := json.Marshal(state)
		if err != nil {
			http.Error(w, "encode failed", 500)
			return
		}
		_, _ = w.Write(data)
		return
	}
	if r.Method != http.MethodPut || !strings.HasPrefix(r.URL.Path, "/config/") {
		http.NotFound(w, r)
		return
	}
	if !c.primary {
		http.Error(w, "replica is read-only", 403)
		return
	}
	key := strings.TrimPrefix(r.URL.Path, "/config/")
	if key == "" || len(key) > 80 || strings.Contains(key, "/") {
		http.Error(w, "invalid key", 400)
		return
	}
	expected, err := strconv.ParseUint(r.Header.Get("If-Match"), 10, 64)
	if err != nil {
		http.Error(w, "If-Match version is required", 400)
		return
	}
	var value *string
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096))
	if err = dec.Decode(&value); err != nil || value == nil {
		http.Error(w, "expected JSON string", 400)
		return
	}
	if dec.Decode(new(any)) != io.EOF {
		http.Error(w, "trailing JSON", 400)
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.state.Version != expected {
		http.Error(w, "version conflict", 409)
		return
	}
	if expected == ^uint64(0) {
		http.Error(w, "version exhausted", 409)
		return
	}
	next := clone(c.state)
	next.Version++
	next.Values[key] = *value
	if err = c.save(next); errors.Is(err, errSnapshotSize) {
		http.Error(w, err.Error(), http.StatusRequestEntityTooLarge)
		return
	} else if err != nil {
		http.Error(w, "persist failed", 500)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(next)
}

// Sync 通过真实 HTTP 拉取主节点。只有从节点可应用更高版本。
func (c *Center) Sync(ctx context.Context, client *http.Client, primaryURL string) error {
	if c.primary {
		return errors.New("primary cannot pull replicas")
	}
	req, err := http.NewRequestWithContext(ctx, "GET", primaryURL+"/snapshot", nil)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+c.token)
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return fmt.Errorf("snapshot HTTP %d", resp.StatusCode)
	}
	var next Snapshot
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxSnapshot+1))
	if err != nil {
		return err
	}
	if len(data) > maxSnapshot {
		return errSnapshotSize
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	if err = dec.Decode(&next); err != nil {
		return err
	}
	if next.Values == nil {
		return errors.New("invalid snapshot")
	}
	if err = dec.Decode(new(any)); err != io.EOF {
		return errors.New("invalid trailing snapshot")
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if next.Version < c.state.Version {
		return errors.New("stale primary snapshot")
	}
	if next.Version == c.state.Version {
		return nil
	}
	return c.save(next)
}

func main() {
	dir, err := os.MkdirTemp("", "config-demo-")
	if err != nil {
		log.Fatal(err)
	}
	defer os.RemoveAll(dir)
	primary, err := NewCenter(filepath.Join(dir, "primary.json"), "demo-secret", true)
	if err != nil {
		log.Fatal(err)
	}
	replica, err := NewCenter(filepath.Join(dir, "replica.json"), "demo-secret", false)
	if err != nil {
		log.Fatal(err)
	}
	p := httptest.NewServer(primary)
	defer p.Close()
	r := httptest.NewServer(replica)
	defer r.Close()
	client := &http.Client{Timeout: 2 * time.Second}
	req, _ := http.NewRequest("PUT", p.URL+"/config/greeting", bytes.NewBufferString(`"你好 Go"`))
	req.Header.Set("Authorization", "Bearer demo-secret")
	req.Header.Set("If-Match", "0")
	resp, err := client.Do(req)
	if err != nil {
		log.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != 200 {
		log.Fatal(resp.Status)
	}
	if err = replica.Sync(context.Background(), client, p.URL); err != nil {
		log.Fatal(err)
	}
	// after=0 会返回当前更高版本。长轮询等待和取消在测试中覆盖。
	req, _ = http.NewRequest("GET", r.URL+"/watch?after=0", nil)
	req.Header.Set("Authorization", "Bearer demo-secret")
	resp, err = client.Do(req)
	if err != nil {
		log.Fatal(err)
	}
	defer resp.Body.Close()
	var snapshot Snapshot
	if err = json.NewDecoder(resp.Body).Decode(&snapshot); err != nil {
		log.Fatal(err)
	}
	fmt.Printf("从节点订阅结果，版本 %d，配置 %v\n", snapshot.Version, snapshot.Values)
}
