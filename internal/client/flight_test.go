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

func TestRemoteMovementStartReconstructsWithoutDestinationTeleport(t *testing.T) {
	serverIdleAt := time.Unix(10, 0)
	for _, clientIdleAt := range []time.Time{time.Unix(-10_000, 0), time.Unix(10_000, 0)} {
		flight := NewAuthoritativeFlight(movement.State{
			Position: movement.Point{X: 40}, Destination: movement.Point{X: 40}, UpdatedAt: serverIdleAt,
		}, clientIdleAt)
		serverStartedAt := serverIdleAt.Add(time.Second)
		clientDeliveredAt := clientIdleAt.Add(1100 * time.Millisecond)
		destination := movement.Point{X: 1000}
		if !flight.ApplyAuthoritative(movement.State{
			Position: movement.Point{X: 40}, Destination: destination, Speed: 120, UpdatedAt: serverStartedAt,
		}, clientDeliveredAt) {
			t.Fatal("new movement start was rejected")
		}
		got := flight.State.Position.X
		if got != 52 {
			t.Fatalf("client clock %s: delivery reconstructed position = %v, want 52 from anchored server elapsed time", clientIdleAt, got)
		}
		if got == destination.X {
			t.Fatalf("client clock %s: movement-start delivery teleported to destination", clientIdleAt)
		}
	}
}

func TestRemoteMovementReconstructionIsMonotonicAcrossAuthoritativeStarts(t *testing.T) {
	startedAt := time.Unix(20, 0)
	flight := NewAuthoritativeFlight(movement.State{
		Position: movement.Point{}, Destination: movement.Point{X: 1000}, Speed: 120, UpdatedAt: startedAt,
	}, startedAt)
	firstDelivery := startedAt.Add(100 * time.Millisecond)
	firstPosition := flight.State.At(firstDelivery).Position.X
	updateAt := startedAt.Add(200 * time.Millisecond)
	if !flight.ApplyAuthoritative(movement.State{
		Position: movement.Point{X: 24}, Destination: movement.Point{X: 1000}, Speed: 120, UpdatedAt: updateAt,
	}, updateAt.Add(100*time.Millisecond)) {
		t.Fatal("newer movement state was rejected")
	}
	secondPosition := flight.State.Position.X
	laterPosition := flight.State.At(updateAt.Add(200 * time.Millisecond)).Position.X
	if firstPosition > secondPosition || secondPosition > laterPosition {
		t.Fatalf("trajectory rewound: first=%v second=%v later=%v", firstPosition, secondPosition, laterPosition)
	}
	if secondPosition != 36 {
		t.Fatalf("second reconstruction = %v, want 36 from authoritative timestamp and start", secondPosition)
	}
}

func TestStaleAuthoritativeMovementCannotReplaceNewerState(t *testing.T) {
	startedAt := time.Unix(30, 0)
	flight := NewAuthoritativeFlight(movement.State{
		Position: movement.Point{}, Destination: movement.Point{X: 100}, Speed: 120, UpdatedAt: startedAt,
	}, startedAt)
	newerAt := startedAt.Add(time.Second)
	newerDestination := movement.Point{X: 500}
	if !flight.ApplyAuthoritative(movement.State{
		Position: movement.Point{X: 100}, Destination: newerDestination, Speed: 120, UpdatedAt: newerAt,
	}, newerAt) {
		t.Fatal("newer state was rejected")
	}
	staleAt := startedAt.Add(500 * time.Millisecond)
	if flight.ApplyAuthoritative(movement.State{
		Position: movement.Point{X: 50}, Destination: movement.Point{X: -500}, Speed: 120, UpdatedAt: staleAt,
	}, newerAt.Add(time.Second)) {
		t.Fatalf("stale state at %s was accepted", staleAt)
	}
	if flight.State.Destination != newerDestination {
		t.Fatalf("stale state replaced destination with %+v", flight.State.Destination)
	}
	equalTimestampDestination := movement.Point{X: 750}
	if !flight.ApplyAuthoritative(movement.State{
		Position: movement.Point{X: 100}, Destination: equalTimestampDestination, Speed: 120, UpdatedAt: newerAt,
	}, newerAt) {
		t.Fatal("later-delivered state with the same wire timestamp was rejected")
	}
	if flight.State.Destination != equalTimestampDestination {
		t.Fatalf("equal-timestamp state destination = %+v, want %+v", flight.State.Destination, equalTimestampDestination)
	}
}

func TestRemoteMovementStartDoesNotRewindPreviouslyRenderedPosition(t *testing.T) {
	idleAt := time.Unix(40, 0)
	flight := NewAuthoritativeFlight(movement.State{
		Position: movement.Point{X: 12}, Destination: movement.Point{X: 12}, UpdatedAt: idleAt,
	}, idleAt)
	startedAt := idleAt.Add(time.Second)
	if !flight.ApplyAuthoritative(movement.State{
		Position: movement.Point{X: 10}, Destination: movement.Point{X: 1000}, Speed: 120, UpdatedAt: startedAt,
	}, startedAt) {
		t.Fatal("movement start was rejected")
	}
	if got := flight.State.Position.X; got != 12 {
		t.Fatalf("movement start rewound rendered position to %v", got)
	}
	if got := flight.State.At(startedAt.Add(100 * time.Millisecond)).Position.X; got <= 12 || got >= 1000 {
		t.Fatalf("movement after start = %v, want forward travel without destination jump", got)
	}
}

func TestRemoteMovementStartCorrectsSevereForwardDivergence(t *testing.T) {
	serverIdleAt := time.Unix(50, 0)
	clientIdleAt := time.Unix(5000, 0)
	flight := NewAuthoritativeFlight(movement.State{
		Position: movement.Point{X: 900}, Destination: movement.Point{X: 900}, UpdatedAt: serverIdleAt,
	}, clientIdleAt)
	if !flight.ApplyAuthoritative(movement.State{
		Position: movement.Point{}, Destination: movement.Point{X: 1000}, Speed: 120, UpdatedAt: serverIdleAt.Add(time.Second),
	}, clientIdleAt.Add(1100*time.Millisecond)) {
		t.Fatal("movement start was rejected")
	}
	if got := flight.State.Position.X; got != 12 {
		t.Fatalf("severe forward divergence retained stale rendered position %v, want decisive correction to 12", got)
	}
}
