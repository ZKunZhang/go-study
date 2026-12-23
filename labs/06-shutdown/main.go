// 默认自动取消演示。加 -wait 后等待 SIGINT 或 SIGTERM。
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"
)

// Run 在停止接收新请求后等待已有请求结束，超过宽限时间就关闭连接。
func Run(ctx context.Context, server *http.Server, listener net.Listener, grace time.Duration) error {
	if grace <= 0 {
		listener.Close()
		return errors.New("grace must be positive")
	}
	served := make(chan error, 1)
	go func() { served <- server.Serve(listener) }()
	select {
	case err := <-served:
		if errors.Is(err, http.ErrServerClosed) {
			return nil
		}
		return err
	case <-ctx.Done():
		shutdownCtx, cancel := context.WithTimeout(context.Background(), grace)
		defer cancel()
		err := server.Shutdown(shutdownCtx)
		if err != nil {
			server.Close()
		}
		serveErr := <-served
		if err != nil {
			return err
		}
		if !errors.Is(serveErr, http.ErrServerClosed) {
			return serveErr
		}
		return nil
	}
}
func main() {
	wait := flag.Bool("wait", false, "等待操作系统信号后退出")
	flag.Parse()
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		panic(err)
	}
	server := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { fmt.Fprintln(w, "Go service ready") }), ReadHeaderTimeout: time.Second}
	fmt.Println("HTTP 服务", ln.Addr(), "等待信号", *wait)
	if !*wait {
		go func() {
			client := &http.Client{Timeout: time.Second}
			resp, e := client.Get("http://" + ln.Addr().String())
			if e == nil {
				io.Copy(io.Discard, resp.Body)
				resp.Body.Close()
			}
			cancel()
		}()
	}
	if err = Run(ctx, server, ln, time.Second); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	fmt.Println("服务已优雅停机")
}
