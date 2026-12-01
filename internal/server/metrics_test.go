package server

import (
	"testing"
	"time"

	"google.golang.org/grpc/codes"
)

func TestMetricsSnapshot(t *testing.T) {
	metrics := NewMetrics()
	method := "/user.v1.UserService/GetUser"

	metrics.Record(method, codes.OK, 100*time.Millisecond)
	metrics.Record(method, codes.NotFound, 300*time.Millisecond)
	metrics.Record("/user.v1.UserService/UpsertUser", codes.OK, 50*time.Millisecond)

	snapshot := metrics.Snapshot()
	if snapshot.Requests != 3 || snapshot.Failures != 1 {
		t.Fatalf("snapshot = %+v, want 3 requests and 1 failure", snapshot)
	}

	stats, ok := snapshot.ByMethod[method]
	if !ok {
		t.Fatalf("missing stats for %q", method)
	}
	if stats.Requests != 2 || stats.Failures != 1 {
		t.Errorf("stats = %+v, want 2 requests and 1 failure", stats)
	}
	if stats.AvgDuration != 200*time.Millisecond {
		t.Errorf("AvgDuration = %v, want 200ms", stats.AvgDuration)
	}
}

func TestMetricsSnapshotEmpty(t *testing.T) {
	snapshot := NewMetrics().Snapshot()
	if snapshot.Requests != 0 || snapshot.Failures != 0 || len(snapshot.ByMethod) != 0 {
		t.Errorf("snapshot = %+v, want empty", snapshot)
	}
}
