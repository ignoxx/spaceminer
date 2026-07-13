package server

import (
	"testing"
	"time"
)

func TestServerMetricsReportTickMailboxAndQueuePressure(t *testing.T) {
	metrics := &serverMetrics{}
	metrics.worldMessageQueued()
	metrics.worldMessageQueued()
	metrics.worldMessageHandled(time.Now().Add(-2 * time.Millisecond))
	metrics.observeWorldTick(4 * time.Millisecond)
	metrics.observeWorldTick(8 * time.Millisecond)
	metrics.observePersistence(6 * time.Millisecond)
	metrics.worldTickMaxSchedulingDelayNanos.Store(uint64(3 * time.Millisecond))
	metrics.observeSessionQueue(3)
	metrics.coalescedStateUpdates.Add(2)
	metrics.droppedStateUpdates.Add(1)

	snapshot := metrics.snapshot()
	if snapshot.WorldTicks != 2 || snapshot.WorldTickMeanMillis != 6 || snapshot.WorldTickMaxMillis != 8 || snapshot.WorldTickMaxSchedulingDelayMillis != 3 {
		t.Fatalf("tick metrics = %+v", snapshot)
	}
	if snapshot.WorldTickLatency.Samples != 2 || snapshot.WorldTickLatency.P99 <= 0 || snapshot.PersistenceLatency.Samples != 1 || snapshot.PersistenceOperations != 1 {
		t.Fatalf("latency distributions = tick %+v persistence %+v", snapshot.WorldTickLatency, snapshot.PersistenceLatency)
	}
	if snapshot.WorldMailboxCurrentDepth != 1 || snapshot.WorldMailboxMaxDepth != 2 || snapshot.WorldMailboxMaxDelayMillis < 2 {
		t.Fatalf("mailbox metrics = %+v", snapshot)
	}
	if snapshot.SessionOutboundCurrentDepth != 3 || snapshot.SessionOutboundMaxDepth != 3 || snapshot.CoalescedStateUpdates != 2 || snapshot.DroppedStateUpdates != 1 {
		t.Fatalf("queue metrics = %+v", snapshot)
	}
}

func TestWorldMailboxAccountingNeverBecomesNegative(t *testing.T) {
	metrics := &serverMetrics{}
	metrics.worldMessageHandled(time.Now())
	metrics.worldMessageQueued()
	metrics.worldMessageHandled(time.Now())
	metrics.worldMessageHandled(time.Now())
	if depth := metrics.snapshot().WorldMailboxCurrentDepth; depth != 0 {
		t.Fatalf("world mailbox depth = %d, want 0", depth)
	}
}
