package client

import (
	"testing"
	"time"

	"github.com/ignoxx/spaceminer/internal/movement"
)

func TestDestinationInputCapturesHeldLMBAndCapsRate(t *testing.T) {
	input := NewDestinationInput()
	now := time.Unix(1, 0)
	if _, sent := input.Update(true, true, movement.Point{X: 1}, false, now); !sent {
		t.Fatal("press did not send")
	}
	if _, sent := input.Update(false, true, movement.Point{X: 2}, true, now.Add(50*time.Millisecond)); sent {
		t.Fatal("sent above 10 Hz")
	}
	if _, sent := input.Update(false, true, movement.Point{X: 2}, true, now.Add(100*time.Millisecond)); !sent {
		t.Fatal("captured drag was blocked by hover")
	}
	if _, sent := input.Update(false, false, movement.Point{}, false, now.Add(101*time.Millisecond)); sent {
		t.Fatal("release sent stop")
	}
}

func TestDestinationInputIgnoresInsignificantChanges(t *testing.T) {
	input := NewDestinationInput()
	now := time.Unix(1, 0)
	input.Update(true, true, movement.Point{X: 1}, false, now)
	if _, sent := input.Update(false, true, movement.Point{X: 1.1}, false, now.Add(time.Second)); sent {
		t.Fatal("insignificant change sent")
	}
}

func TestFlightCorrectionThresholds(t *testing.T) {
	now := time.Unix(1, 0)
	flight := Flight{State: movement.State{Position: movement.Point{X: 1}, Speed: 1, UpdatedAt: now}}
	flight.Correct(movement.State{Position: movement.Point{X: 30}, UpdatedAt: now}, now)
	if flight.State.Position.X != 30 {
		t.Fatalf("severe correction = %v", flight.State.Position.X)
	}
	flight.State = movement.State{Position: movement.Point{}, Speed: 1, UpdatedAt: now}
	flight.Correct(movement.State{Position: movement.Point{X: 4}, Speed: 1, UpdatedAt: now}, now)
	if flight.State.Position.X != 1 {
		t.Fatalf("moderate correction = %v", flight.State.Position.X)
	}
}
