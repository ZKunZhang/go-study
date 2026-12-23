package main

import (
	"bufio"
	"context"
	"fmt"
	"net"
	"testing"
	"time"
)

func TestChatBroadcastAndShutdown(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	c := NewChat()
	done := make(chan error, 1)
	go func() { done <- c.Serve(ctx, ln) }()
	dial := func() net.Conn {
		conn, e := net.Dial("tcp", ln.Addr().String())
		if e != nil {
			t.Fatal(e)
		}
		t.Cleanup(func() { conn.Close() })
		select {
		case <-c.joined:
		case <-time.After(time.Second):
			t.Fatal("join timed out")
		}
		return conn
	}
	a, b := dial(), dial()
	if _, err = fmt.Fprintln(a, "hello"); err != nil {
		t.Fatal(err)
	}
	b.SetReadDeadline(time.Now().Add(time.Second))
	line, err := bufio.NewReader(b).ReadString('\n')
	if err != nil || line != "hello\n" {
		t.Fatalf("%q %v", line, err)
	}
	a.Close()
	cancel()
	select {
	case err = <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(time.Second):
		t.Fatal("server leaked")
	}
	b.SetReadDeadline(time.Now().Add(time.Second))
	if _, err = b.Read(make([]byte, 1)); err == nil {
		t.Fatal("client left open")
	}
}
func TestClosedListener(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	ln.Close()
	if err = NewChat().Serve(context.Background(), ln); err != nil {
		t.Fatal(err)
	}
}
