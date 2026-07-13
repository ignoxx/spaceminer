package server

import (
	"runtime"
	"sort"
	"sync/atomic"
	"time"
)

const metricReservoirSize = 8192

// DurationDistribution is a bounded machine-readable latency summary.
type DurationDistribution struct {
	Samples uint64  `json:"samples"`
	P50     float64 `json:"p50_millis"`
	P95     float64 `json:"p95_millis"`
	P99     float64 `json:"p99_millis"`
	Max     float64 `json:"max_millis"`
}

// MetricsSnapshot is a point-in-time, machine-readable view of server pressure.
// The counters are telemetry only and never participate in game-state decisions.
type MetricsSnapshot struct {
	WorldTicks                        uint64               `json:"world_ticks"`
	WorldTickMeanMillis               float64              `json:"world_tick_mean_millis"`
	WorldTickMaxMillis                float64              `json:"world_tick_max_millis"`
	WorldTickOverruns                 uint64               `json:"world_tick_overruns"`
	WorldTickMaxSchedulingDelayMillis float64              `json:"world_tick_max_scheduling_delay_millis"`
	WorldTickLatency                  DurationDistribution `json:"world_tick_latency"`
	WorldMailboxCurrentDepth          int64                `json:"world_mailbox_current_depth"`
	WorldMailboxMaxDepth              int64                `json:"world_mailbox_max_depth"`
	WorldMailboxMaxDelayMillis        float64              `json:"world_mailbox_max_delay_millis"`
	WorldMailboxLatency               DurationDistribution `json:"world_mailbox_latency"`
	SessionOutboundCurrentDepth       int64                `json:"session_outbound_current_depth"`
	SessionOutboundMaxDepth           int64                `json:"session_outbound_max_depth"`
	SessionOutboundMaxPerSessionDepth int64                `json:"session_outbound_max_per_session_depth"`
	DroppedStateUpdates               uint64               `json:"dropped_state_updates"`
	CoalescedStateUpdates             uint64               `json:"coalesced_state_updates"`
	DroppedEssentialMessages          uint64               `json:"dropped_essential_messages"`
	OutboundMessages                  uint64               `json:"outbound_messages"`
	OutboundBytes                     uint64               `json:"outbound_bytes"`
	ActiveSessions                    int64                `json:"active_sessions"`
	PersistenceLatency                DurationDistribution `json:"persistence_latency"`
	PersistenceOperations             uint64               `json:"persistence_operations"`
	AuthoritativeShips                int64                `json:"authoritative_ships"`
	AuthoritativeAsteroids            int64                `json:"authoritative_asteroids"`
	MaterializedWorldCells            int64                `json:"materialized_world_cells"`
	HeapAllocBytes                    uint64               `json:"heap_alloc_bytes"`
	HeapObjects                       uint64               `json:"heap_objects"`
	TotalAllocBytes                   uint64               `json:"total_alloc_bytes"`
	GCCount                           uint32               `json:"gc_count"`
	GCPauseTotalMillis                float64              `json:"gc_pause_total_millis"`
}

type durationReservoir struct {
	next   atomic.Uint64
	values [metricReservoirSize]atomic.Uint64
}

func (r *durationReservoir) observe(value time.Duration) {
	if value < 0 {
		value = 0
	}
	index := r.next.Add(1) - 1
	r.values[index%metricReservoirSize].Store(uint64(value))
}

func (r *durationReservoir) snapshot() DurationDistribution {
	total := r.next.Load()
	count := min(total, uint64(metricReservoirSize))
	values := make([]uint64, 0, count)
	for i := uint64(0); i < count; i++ {
		if value := r.values[i].Load(); value > 0 {
			values = append(values, value)
		}
	}
	if len(values) == 0 {
		return DurationDistribution{Samples: total}
	}
	sort.Slice(values, func(i, j int) bool { return values[i] < values[j] })
	millis := func(value uint64) float64 { return float64(value) / float64(time.Millisecond) }
	percentile := func(p float64) float64 {
		index := int(float64(len(values)-1) * p)
		return millis(values[index])
	}
	return DurationDistribution{Samples: total, P50: percentile(.50), P95: percentile(.95), P99: percentile(.99), Max: millis(values[len(values)-1])}
}

type serverMetrics struct {
	worldTicks                        atomic.Uint64
	worldTickNanos                    atomic.Uint64
	worldTickMaxNanos                 atomic.Uint64
	worldTickOverruns                 atomic.Uint64
	worldTickMaxSchedulingDelayNanos  atomic.Uint64
	worldTickLatency                  durationReservoir
	worldMailboxDepth                 atomic.Int64
	worldMailboxMaxDepth              atomic.Int64
	worldMailboxMaxDelayNanos         atomic.Uint64
	worldMailboxLatency               durationReservoir
	sessionOutboundDepth              atomic.Int64
	sessionOutboundMaxDepth           atomic.Int64
	sessionOutboundMaxPerSessionDepth atomic.Int64
	droppedStateUpdates               atomic.Uint64
	coalescedStateUpdates             atomic.Uint64
	droppedEssentialMessages          atomic.Uint64
	outboundMessages                  atomic.Uint64
	outboundBytes                     atomic.Uint64
	activeSessions                    atomic.Int64
	persistenceLatency                durationReservoir
	persistenceOperations             atomic.Uint64
	authoritativeShips                atomic.Int64
	authoritativeAsteroids            atomic.Int64
	materializedWorldCells            atomic.Int64
}

func (m *serverMetrics) observeWorldTick(elapsed time.Duration) {
	m.worldTicks.Add(1)
	m.worldTickNanos.Add(uint64(elapsed))
	updateMaxUint64(&m.worldTickMaxNanos, uint64(elapsed))
	m.worldTickLatency.observe(elapsed)
	if elapsed > worldTickInterval {
		m.worldTickOverruns.Add(1)
	}
}

func (m *serverMetrics) worldMessageQueued() {
	depth := m.worldMailboxDepth.Add(1)
	updateMaxInt64(&m.worldMailboxMaxDepth, depth)
}

func (m *serverMetrics) worldMessageHandled(queuedAt time.Time) {
	if queuedAt.IsZero() {
		return
	}
	for depth := m.worldMailboxDepth.Load(); depth > 0; depth = m.worldMailboxDepth.Load() {
		if m.worldMailboxDepth.CompareAndSwap(depth, depth-1) {
			break
		}
	}
	delay := time.Since(queuedAt)
	updateMaxUint64(&m.worldMailboxMaxDelayNanos, uint64(delay))
	m.worldMailboxLatency.observe(delay)
}

func (m *serverMetrics) observePersistence(elapsed time.Duration) {
	m.persistenceOperations.Add(1)
	m.persistenceLatency.observe(elapsed)
}

func (m *serverMetrics) observeSessionQueue(delta int64) {
	depth := m.sessionOutboundDepth.Add(delta)
	updateMaxInt64(&m.sessionOutboundMaxDepth, depth)
}

func (m *serverMetrics) observeSessionLocalDepth(depth int) {
	updateMaxInt64(&m.sessionOutboundMaxPerSessionDepth, int64(depth))
}

func (m *serverMetrics) snapshot() MetricsSnapshot {
	ticks := m.worldTicks.Load()
	mean := float64(0)
	if ticks > 0 {
		mean = float64(m.worldTickNanos.Load()) / float64(ticks) / float64(time.Millisecond)
	}
	var memory runtime.MemStats
	runtime.ReadMemStats(&memory)
	return MetricsSnapshot{
		WorldTicks: ticks, WorldTickMeanMillis: mean,
		WorldTickMaxMillis:                float64(m.worldTickMaxNanos.Load()) / float64(time.Millisecond),
		WorldTickOverruns:                 m.worldTickOverruns.Load(),
		WorldTickMaxSchedulingDelayMillis: float64(m.worldTickMaxSchedulingDelayNanos.Load()) / float64(time.Millisecond),
		WorldTickLatency:                  m.worldTickLatency.snapshot(),
		WorldMailboxCurrentDepth:          m.worldMailboxDepth.Load(),
		WorldMailboxMaxDepth:              m.worldMailboxMaxDepth.Load(),
		WorldMailboxMaxDelayMillis:        float64(m.worldMailboxMaxDelayNanos.Load()) / float64(time.Millisecond),
		WorldMailboxLatency:               m.worldMailboxLatency.snapshot(),
		SessionOutboundCurrentDepth:       m.sessionOutboundDepth.Load(),
		SessionOutboundMaxDepth:           m.sessionOutboundMaxDepth.Load(),
		SessionOutboundMaxPerSessionDepth: m.sessionOutboundMaxPerSessionDepth.Load(),
		DroppedStateUpdates:               m.droppedStateUpdates.Load(),
		CoalescedStateUpdates:             m.coalescedStateUpdates.Load(),
		DroppedEssentialMessages:          m.droppedEssentialMessages.Load(),
		OutboundMessages:                  m.outboundMessages.Load(),
		OutboundBytes:                     m.outboundBytes.Load(),
		ActiveSessions:                    m.activeSessions.Load(),
		PersistenceLatency:                m.persistenceLatency.snapshot(),
		PersistenceOperations:             m.persistenceOperations.Load(),
		AuthoritativeShips:                m.authoritativeShips.Load(),
		AuthoritativeAsteroids:            m.authoritativeAsteroids.Load(),
		MaterializedWorldCells:            m.materializedWorldCells.Load(),
		HeapAllocBytes:                    memory.HeapAlloc,
		HeapObjects:                       memory.HeapObjects,
		TotalAllocBytes:                   memory.TotalAlloc,
		GCCount:                           memory.NumGC,
		GCPauseTotalMillis:                float64(memory.PauseTotalNs) / float64(time.Millisecond),
	}
}

func updateMaxUint64(value *atomic.Uint64, candidate uint64) {
	for current := value.Load(); candidate > current; current = value.Load() {
		if value.CompareAndSwap(current, candidate) {
			return
		}
	}
}

func updateMaxInt64(value *atomic.Int64, candidate int64) {
	for current := value.Load(); candidate > current; current = value.Load() {
		if value.CompareAndSwap(current, candidate) {
			return
		}
	}
}
