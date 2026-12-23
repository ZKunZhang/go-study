package main

import (
	"context"
	"google.golang.org/grpc/codes"
	pb "google.golang.org/grpc/health/grpc_health_v1"
	"google.golang.org/grpc/status"
	"testing"
	"time"
)

func TestRPC(t *testing.T) {
	c, h, cleanup, err := start()
	if err != nil {
		t.Fatal(err)
	}
	defer cleanup()
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	req := &pb.HealthCheckRequest{Service: "orders"}
	for _, want := range []pb.HealthCheckResponse_ServingStatus{pb.HealthCheckResponse_SERVING, pb.HealthCheckResponse_NOT_SERVING} {
		r, err := c.Check(ctx, req)
		if err != nil || r.Status != want {
			t.Fatal(r, err)
		}
		h.Shutdown()
	}
	if _, err := c.Check(ctx, &pb.HealthCheckRequest{Service: "missing"}); status.Code(err) != codes.NotFound {
		t.Fatal(err)
	}
	cancel()
	if _, err := c.Check(ctx, req); status.Code(err) != codes.Canceled {
		t.Fatal(err)
	}
}
