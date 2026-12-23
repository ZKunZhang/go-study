// 按行分帧的 TCP 聊天室，限制消息长度和慢客户端的写入时间。
package main

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"net"
	"sync"
	"time"
)

type peer struct {
	conn net.Conn
	mu   sync.Mutex
}
type Chat struct {
	mu      sync.Mutex
	clients map[*peer]struct{}
	joined  chan struct{}
}

func NewChat() *Chat {
	return &Chat{clients: make(map[*peer]struct{}), joined: make(chan struct{}, 128)}
}
func (c *Chat) broadcast(sender *peer, line string) {
	c.mu.Lock()
	peers := make([]*peer, 0, len(c.clients))
	for p := range c.clients {
		if p != sender {
			peers = append(peers, p)
		}
	}
	c.mu.Unlock()
	for _, p := range peers {
		p.mu.Lock()
		p.conn.SetWriteDeadline(time.Now().Add(500 * time.Millisecond))
		_, err := fmt.Fprintln(p.conn, line)
		p.mu.Unlock()
		if err != nil {
			p.conn.Close()
		}
	}
}
func (c *Chat) Serve(ctx context.Context, ln net.Listener) error {
	var wg sync.WaitGroup
	finished := make(chan struct{})
	go func() {
		select {
		case <-ctx.Done():
			ln.Close()
			c.mu.Lock()
			for p := range c.clients {
				p.conn.Close()
			}
			c.mu.Unlock()
		case <-finished:
		}
	}()
	defer close(finished)
	for {
		conn, err := ln.Accept()
		if err != nil {
			c.mu.Lock()
			for p := range c.clients {
				p.conn.Close()
			}
			c.mu.Unlock()
			wg.Wait()
			if ctx.Err() != nil || errors.Is(err, net.ErrClosed) {
				return nil
			}
			return err
		}
		p := &peer{conn: conn}
		c.mu.Lock()
		c.clients[p] = struct{}{}
		c.mu.Unlock()
		// Accept 与取消可能同时完成，确保刚加入的连接也能退出。
		if ctx.Err() != nil {
			conn.Close()
		}
		select {
		case c.joined <- struct{}{}:
		default:
		}
		wg.Add(1)
		go func() {
			defer wg.Done()
			defer conn.Close()
			defer func() { c.mu.Lock(); delete(c.clients, p); c.mu.Unlock() }()
			scanner := bufio.NewScanner(conn)
			scanner.Buffer(make([]byte, 1024), 64<<10)
			for scanner.Scan() {
				c.broadcast(p, scanner.Text())
			}
		}()
	}
}
func main() {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		panic(err)
	}
	c := NewChat()
	done := make(chan error, 1)
	go func() { done <- c.Serve(ctx, ln) }()
	a, err := net.Dial("tcp", ln.Addr().String())
	if err != nil {
		panic(err)
	}
	defer a.Close()
	<-c.joined
	b, err := net.Dial("tcp", ln.Addr().String())
	if err != nil {
		panic(err)
	}
	defer b.Close()
	<-c.joined
	a.SetWriteDeadline(time.Now().Add(time.Second))
	if _, err = fmt.Fprintln(a, "你好，Go 聊天室"); err != nil {
		panic(err)
	}
	b.SetReadDeadline(time.Now().Add(time.Second))
	line, err := bufio.NewReader(b).ReadString('\n')
	if err != nil {
		panic(err)
	}
	fmt.Print("客户端 B 收到 ", line)
	cancel()
	if err := <-done; err != nil {
		panic(err)
	}
}
