package server

import (
	"sync/atomic"
	"time"
)

// MetricsSnapshot is a point-in-time, machine-readable view of server pressure.
// The counters are telemetry only and never participate in game-state decisions.
type MetricsSnapshot struct {
	WorldTicks                        uint64  `json:"world_ticks"`
	WorldTickMeanMillis               float64 `json:"world_tick_mean_millis"`
	WorldTickMaxMillis                float64 `json:"world_tick_max_millis"`
	WorldTickOverruns                 uint64  `json:"world_tick_overruns"`
	WorldTickMaxSchedulingDelayMillis float64 `json:"world_tick_max_scheduling_delay_millis"`
	WorldMailboxCurrentDepth          int64   `json:"world_mailbox_current_depth"`
	WorldMailboxMaxDepth              int64   `json:"world_mailbox_max_depth"`
	WorldMailboxMaxDelayMillis        float64 `json:"world_mailbox_max_delay_millis"`
	SessionOutboundCurrentDepth       int64   `json:"session_outbound_current_depth"`
	SessionOutboundMaxDepth           int64   `json:"session_outbound_max_depth"`
	DroppedStateUpdates               uint64  `json:"dropped_state_updates"`
	CoalescedStateUpdates             uint64  `json:"coalesced_state_updates"`
	DroppedEssentialMessages          uint64  `json:"dropped_essential_messages"`
	OutboundMessages                  uint64  `json:"outbound_messages"`
	OutboundBytes                     uint64  `json:"outbound_bytes"`
	ActiveSessions                    int64   `json:"active_sessions"`
}

type serverMetrics struct {
	worldTicks                       atomic.Uint64
	worldTickNanos                   atomic.Uint64
	worldTickMaxNanos                atomic.Uint64
	worldTickOverruns                atomic.Uint64
	worldTickMaxSchedulingDelayNanos atomic.Uint64
	worldMailboxDepth                atomic.Int64
	worldMailboxMaxDepth             atomic.Int64
	worldMailboxMaxDelayNanos        atomic.Uint64
	sessionOutboundDepth             atomic.Int64
	sessionOutboundMaxDepth          atomic.Int64
	droppedStateUpdates              atomic.Uint64
	coalescedStateUpdates            atomic.Uint64
	droppedEssentialMessages         atomic.Uint64
	outboundMessages                 atomic.Uint64
	outboundBytes                    atomic.Uint64
	activeSessions                   atomic.Int64
}

func (m *serverMetrics) observeWorldTick(elapsed time.Duration) {
	m.worldTicks.Add(1)
	m.worldTickNanos.Add(uint64(elapsed))
	updateMaxUint64(&m.worldTickMaxNanos, uint64(elapsed))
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
	m.worldMailboxDepth.Add(-1)
	updateMaxUint64(&m.worldMailboxMaxDelayNanos, uint64(time.Since(queuedAt)))
}

func (m *serverMetrics) observeSessionQueue(delta int64) {
	depth := m.sessionOutboundDepth.Add(delta)
	updateMaxInt64(&m.sessionOutboundMaxDepth, depth)
}

func (m *serverMetrics) snapshot() MetricsSnapshot {
	ticks := m.worldTicks.Load()
	mean := float64(0)
	if ticks > 0 {
		mean = float64(m.worldTickNanos.Load()) / float64(ticks) / float64(time.Millisecond)
	}
	return MetricsSnapshot{
		WorldTicks: ticks, WorldTickMeanMillis: mean,
		WorldTickMaxMillis:                float64(m.worldTickMaxNanos.Load()) / float64(time.Millisecond),
		WorldTickOverruns:                 m.worldTickOverruns.Load(),
		WorldTickMaxSchedulingDelayMillis: float64(m.worldTickMaxSchedulingDelayNanos.Load()) / float64(time.Millisecond),
		WorldMailboxCurrentDepth:          m.worldMailboxDepth.Load(),
		WorldMailboxMaxDepth:              m.worldMailboxMaxDepth.Load(),
		WorldMailboxMaxDelayMillis:        float64(m.worldMailboxMaxDelayNanos.Load()) / float64(time.Millisecond),
		SessionOutboundCurrentDepth:       m.sessionOutboundDepth.Load(),
		SessionOutboundMaxDepth:           m.sessionOutboundMaxDepth.Load(),
		DroppedStateUpdates:               m.droppedStateUpdates.Load(),
		CoalescedStateUpdates:             m.coalescedStateUpdates.Load(),
		DroppedEssentialMessages:          m.droppedEssentialMessages.Load(),
		OutboundMessages:                  m.outboundMessages.Load(),
		OutboundBytes:                     m.outboundBytes.Load(),
		ActiveSessions:                    m.activeSessions.Load(),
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
