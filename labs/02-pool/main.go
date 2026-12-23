// 连接池用有界 channel 保存空闲连接，用 context 控制等待时间。
package main

import (
	"context"
	"errors"
	"fmt"
	"net"
	"sync"
	"time"
)

var ErrClosed = errors.New("pool closed")

type Pool struct {
	mu     sync.Mutex
	idle   chan net.Conn
	done   chan struct{}
	closed bool
}

// NewPool 预建连接，创建失败时回收已经建立的连接。
func NewPool(ctx context.Context, size int, dial func(context.Context) (net.Conn, error)) (*Pool, error) {
	if size <= 0 {
		return nil, errors.New("size must be positive")
	}
	p := &Pool{idle: make(chan net.Conn, size), done: make(chan struct{})}
	for i := 0; i < size; i++ {
		c, err := dial(ctx)
		if err != nil {
			p.Close()
			return nil, err
		}
		p.idle <- c
	}
	return p, nil
}

// Lease 保证归还操作幂等。调用方归还后不能再使用连接。
type Lease struct {
	Conn net.Conn
	once sync.Once
	pool *Pool
}

func (p *Pool) Acquire(ctx context.Context) (*Lease, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	case <-p.done:
		return nil, ErrClosed
	case c := <-p.idle:
		p.mu.Lock()
		defer p.mu.Unlock()
		if p.closed {
			c.Close()
			return nil, ErrClosed
		}
		return &Lease{Conn: c, pool: p}, nil
	}
}
func (l *Lease) Release() {
	l.once.Do(func() {
		p := l.pool
		p.mu.Lock()
		defer p.mu.Unlock()
		if p.closed {
			l.Conn.Close()
		} else {
			p.idle <- l.Conn
		}
	})
}

// Close 立即关闭空闲连接，借出的连接在归还时关闭。
func (p *Pool) Close() {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.closed {
		return
	}
	p.closed = true
	close(p.done)
	for {
		select {
		case c := <-p.idle:
			c.Close()
		default:
			return
		}
	}
}
func main() {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		panic(err)
	}
	defer listener.Close()
	accepted := make(chan net.Conn, 1)
	go func() {
		c, e := listener.Accept()
		if e == nil {
			accepted <- c
		}
	}()
	p, err := NewPool(context.Background(), 1, func(ctx context.Context) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, "tcp", listener.Addr().String())
	})
	if err != nil {
		panic(err)
	}
	defer p.Close()
	peer := <-accepted
	defer peer.Close()
	lease, _ := p.Acquire(context.Background())
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Millisecond)
	defer cancel()
	_, err = p.Acquire(ctx)
	fmt.Println("连接耗尽时等待超时", err)
	lease.Release()
	next, err := p.Acquire(context.Background())
	if err != nil {
		panic(err)
	}
	next.Release()
	fmt.Println("连接已复用")
}
