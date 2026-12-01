package server

import (
	"sync"
	"time"

	"google.golang.org/grpc/codes"
)

// Metrics is a small in-process counter set for unary RPCs.
// It is intentionally dependency-free: snapshots are emitted to the structured
// logger by the health loop.
type Metrics struct {
	mu        sync.Mutex
	requests  uint64
	failures  uint64
	methods   map[string]*methodStats
	startedAt time.Time
}

type methodStats struct {
	requests uint64
	failures uint64
	duration time.Duration
}

type MethodSnapshot struct {
	Requests    uint64
	Failures    uint64
	AvgDuration time.Duration
}

type MetricsSnapshot struct {
	Requests uint64
	Failures uint64
	Uptime   time.Duration
	ByMethod map[string]MethodSnapshot
}

func NewMetrics() *Metrics {
	return &Metrics{
		methods:   make(map[string]*methodStats),
		startedAt: time.Now(),
	}
}

func (m *Metrics) Record(method string, code codes.Code, duration time.Duration) {
	m.mu.Lock()
	defer m.mu.Unlock()

	m.requests++
	stats, ok := m.methods[method]
	if !ok {
		stats = &methodStats{}
		m.methods[method] = stats
	}
	stats.requests++
	stats.duration += duration

	if code != codes.OK {
		m.failures++
		stats.failures++
	}
}

func (m *Metrics) Snapshot() MetricsSnapshot {
	m.mu.Lock()
	defer m.mu.Unlock()

	snapshot := MetricsSnapshot{
		Requests: m.requests,
		Failures: m.failures,
		Uptime:   time.Since(m.startedAt),
		ByMethod: make(map[string]MethodSnapshot, len(m.methods)),
	}
	for method, stats := range m.methods {
		avg := time.Duration(0)
		if stats.requests > 0 {
			avg = stats.duration / time.Duration(stats.requests)
		}
		snapshot.ByMethod[method] = MethodSnapshot{
			Requests:    stats.requests,
			Failures:    stats.failures,
			AvgDuration: avg,
		}
	}
	return snapshot
}
