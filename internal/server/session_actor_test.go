package server

import (
	"testing"
	"time"

	"github.com/ignoxx/spaceminer/internal/movement"
	"github.com/ignoxx/spaceminer/internal/protocol"
)

func TestSessionActorCoalescesMovementToNewestStatePerShip(t *testing.T) {
	session := &sessionActor{outbound: make(chan outboundFrame, 1), movement: make(map[string][]byte), writerBusy: true, metrics: &serverMetrics{}}
	now := time.Unix(1, 0)
	session.enqueueMovement(MovementUpdate{ShipID: "ship:one", State: movement.State{Destination: movement.Point{X: 10}, UpdatedAt: now}})
	session.enqueueMovement(MovementUpdate{ShipID: "ship:one", State: movement.State{Destination: movement.Point{X: 20}, UpdatedAt: now}})
	if len(session.movement) != 1 {
		t.Fatalf("pending movement states = %d, want 1", len(session.movement))
	}
	envelope, err := protocol.UnmarshalServer(session.movement["ship:one"])
	if err != nil {
		t.Fatal(err)
	}
	if got := envelope.GetMovement().GetDestination().GetX(); got != 200 {
		t.Fatalf("newest destination = %d, want 200", got)
	}
}

func TestSessionActorBoundsEssentialOutboundWork(t *testing.T) {
	session := &sessionActor{outbound: make(chan outboundFrame, 1), movement: make(map[string][]byte), writerBusy: true, metrics: &serverMetrics{}}
	payloads := make([][]byte, sessionEssentialCapacity+1)
	if session.enqueueEssential(payloads...) {
		t.Fatal("essential work above capacity was accepted")
	}
	if len(session.essential) != 0 {
		t.Fatalf("partial essential enqueue left %d messages", len(session.essential))
	}
}

func TestSessionActorAccountsForCompletedWriteOnActor(t *testing.T) {
	metrics := &serverMetrics{}
	metrics.observeSessionQueue(1)
	session := &sessionActor{outbound: make(chan outboundFrame, 1), movement: make(map[string][]byte), writerBusy: true, metrics: metrics}

	session.outboundWriteCompleted()

	if session.writerBusy {
		t.Fatal("completed write remained busy")
	}
	if got := metrics.snapshot().SessionOutboundCurrentDepth; got != 0 {
		t.Fatalf("outbound queue depth = %d, want 0", got)
	}
}
