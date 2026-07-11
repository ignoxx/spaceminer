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
	metrics.worldTickMaxSchedulingDelayNanos.Store(uint64(3 * time.Millisecond))
	metrics.observeSessionQueue(3)
	metrics.coalescedStateUpdates.Add(2)
	metrics.droppedStateUpdates.Add(1)

	snapshot := metrics.snapshot()
	if snapshot.WorldTicks != 1 || snapshot.WorldTickMeanMillis != 4 || snapshot.WorldTickMaxMillis != 4 || snapshot.WorldTickMaxSchedulingDelayMillis != 3 {
		t.Fatalf("tick metrics = %+v", snapshot)
	}
	if snapshot.WorldMailboxCurrentDepth != 1 || snapshot.WorldMailboxMaxDepth != 2 || snapshot.WorldMailboxMaxDelayMillis < 2 {
		t.Fatalf("mailbox metrics = %+v", snapshot)
	}
	if snapshot.SessionOutboundCurrentDepth != 3 || snapshot.SessionOutboundMaxDepth != 3 || snapshot.CoalescedStateUpdates != 2 || snapshot.DroppedStateUpdates != 1 {
		t.Fatalf("queue metrics = %+v", snapshot)
	}
}
