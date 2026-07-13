package client

import (
	"testing"
	"time"

	"github.com/ignoxx/spaceminer/internal/exploration"
	"github.com/ignoxx/spaceminer/internal/movement"
	spaceminerpb "github.com/ignoxx/spaceminer/proto/spaceminer/v1"
)

func TestTravelPresentationKeepsSavedAutopilotAndOrdinaryDestinationsDistinct(t *testing.T) {
	personalMap := exploration.NewMap()
	personalMap.Destinations["camp"] = exploration.SavedCoordinate{ID: "camp", Label: "Camp", Point: movement.Point{X: 12}}
	var presentation TravelPresentation
	if presentation.SelectSaved(personalMap, "unknown") || !presentation.SelectSaved(personalMap, "camp") {
		t.Fatal("saved destination selection did not enforce the personal map")
	}
	presentation.ApplyAuthoritative(&spaceminerpb.MovementUpdate{Moving: true, Destination: &spaceminerpb.QuantizedPoint{X: 120}, TravelMode: spaceminerpb.TravelMode_TRAVEL_MODE_AUTOPILOT, SavedDestinationId: "camp"})
	if presentation.ActiveAutopilot == nil || presentation.OrdinaryDestination != nil || presentation.SelectedSaved.ID != "camp" {
		t.Fatalf("autopilot presentation = %+v", presentation)
	}
	presentation.ApplyAuthoritative(&spaceminerpb.MovementUpdate{Moving: true, Destination: &spaceminerpb.QuantizedPoint{X: 240}})
	if presentation.ActiveAutopilot != nil || presentation.OrdinaryDestination == nil || presentation.OrdinaryDestination.X != 24 {
		t.Fatalf("ordinary presentation = %+v", presentation)
	}
	presentation.ApplyAuthoritative(&spaceminerpb.MovementUpdate{})
	if presentation.ActiveAutopilot != nil || presentation.OrdinaryDestination != nil {
		t.Fatalf("arrival retained active destination = %+v", presentation)
	}
}

func TestFreshTravelPresentationRestoresOnlyAuthoritativeReconnectState(t *testing.T) {
	stale := TravelPresentation{SelectedSaved: &exploration.SavedCoordinate{ID: "stale"}, OrdinaryDestination: &movement.Point{X: 99}}
	_ = stale
	var reconnected TravelPresentation
	reconnected.ApplyAuthoritative(&spaceminerpb.MovementUpdate{Moving: true, Destination: &spaceminerpb.QuantizedPoint{X: 50}, TravelMode: spaceminerpb.TravelMode_TRAVEL_MODE_AUTOPILOT, SavedDestinationId: "live"})
	if reconnected.SelectedSaved != nil || reconnected.OrdinaryDestination != nil || reconnected.ActiveAutopilot == nil || reconnected.ActiveAutopilot.X != 5 {
		t.Fatalf("reconnected presentation resumed stale client input: %+v", reconnected)
	}
}

func TestDestinationInputCapturesHeldLMBPausesAcrossInteractiveTargetsAndCapsRate(t *testing.T) {
	input := NewDestinationInput()
	now := time.Unix(1, 0)
	if _, sent := input.Update(true, true, movement.Point{X: 1}, false, now); !sent {
		t.Fatal("press did not send")
	}
	if _, sent := input.Update(false, true, movement.Point{X: 2}, true, now.Add(50*time.Millisecond)); sent {
		t.Fatal("sent above 10 Hz")
	}
	if _, sent := input.Update(false, true, movement.Point{X: 2}, true, now.Add(100*time.Millisecond)); sent {
		t.Fatal("drag leaked through crossed interactive target")
	}
	if point, sent := input.Update(false, true, movement.Point{X: 3}, false, now.Add(200*time.Millisecond)); !sent || point.X != 3 {
		t.Fatalf("world-owned drag did not resume after leaving interactive target: point=%+v sent=%v", point, sent)
	}
	if _, sent := input.Update(false, false, movement.Point{}, false, now.Add(101*time.Millisecond)); sent {
		t.Fatal("release sent stop")
	}
}

func TestDestinationInputPressStartedOnInteractiveTargetNeverBecomesWorldMovement(t *testing.T) {
	input := NewDestinationInput()
	now := time.Unix(1, 0)
	if _, sent := input.Update(true, true, movement.Point{X: 1}, true, now); sent {
		t.Fatal("interactive press leaked to world")
	}
	if _, sent := input.Update(false, true, movement.Point{X: 2}, false, now.Add(time.Second)); sent {
		t.Fatal("interactive-owned gesture became world movement after leaving target")
	}
	if _, sent := input.Update(false, false, movement.Point{}, false, now.Add(2*time.Second)); sent {
		t.Fatal("release sent movement")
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
