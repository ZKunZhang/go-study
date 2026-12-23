package main

import (
	"context"
	"fmt"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/health"
	pb "google.golang.org/grpc/health/grpc_health_v1"
	"log"
	"net"
	"time"
)

// 复用标准 Health 协议的生成代码。明文连接仅用于本机演示。
func start() (pb.HealthClient, *health.Server, func(), error) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return nil, nil, nil, err
	}
	s := grpc.NewServer()
	h := health.NewServer()
	h.SetServingStatus("orders", pb.HealthCheckResponse_SERVING)
	pb.RegisterHealthServer(s, h)
	go func() {
		if err := s.Serve(l); err != nil {
			log.Print(err)
		}
	}()
	conn, err := grpc.NewClient("passthrough:///"+l.Addr().String(), grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		s.Stop()
		l.Close()
		return nil, nil, nil, err
	}
	return pb.NewHealthClient(conn), h, func() { conn.Close(); s.Stop(); l.Close() }, nil
}
func main() {
	client, h, closeAll, err := start()
	if err != nil {
		log.Fatal(err)
	}
	defer closeAll()
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	for i := 0; i < 2; i++ {
		resp, err := client.Check(ctx, &pb.HealthCheckRequest{Service: "orders"})
		if err != nil {
			panic(err)
		}
		fmt.Println("orders", resp.Status)
		h.Shutdown()
	}
}
