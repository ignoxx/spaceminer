package client

import (
	"fmt"
	"math"
	"testing"
	"time"

	"github.com/ignoxx/spaceminer/internal/exploration"
	"github.com/ignoxx/spaceminer/internal/movement"
	spaceminerpb "github.com/ignoxx/spaceminer/proto/spaceminer/v1"
)

func TestTravelPresentationKeepsSavedAutopilotAndOrdinaryDestinationsDistinct(t *testing.T) {
	personalMap := exploration.NewMap()
	personalMap.Destinations["camp"] = exploration.SavedCoordinate{ID: "camp", Label: "Camp", Point: movement.Point{X: 12}}
	personalMap.Markers["ore"] = exploration.SavedCoordinate{ID: "ore", Label: "Ore", Point: movement.Point{X: 24}}
	var presentation TravelPresentation
	if presentation.SelectSaved(personalMap, "unknown") || !presentation.SelectSaved(personalMap, "camp") {
		t.Fatal("saved destination selection did not enforce the personal map")
	}
	if !presentation.SelectSaved(personalMap, "ore") || presentation.SelectedSaved.ID != "ore" {
		t.Fatalf("marker was not selectable for autopilot: %+v", presentation.SelectedSaved)
	}
	presentation.SelectSaved(personalMap, "camp")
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
	var reconnected TravelPresentation
	reconnected.ApplyAuthoritative(&spaceminerpb.MovementUpdate{Moving: true, Destination: &spaceminerpb.QuantizedPoint{X: 50}, TravelMode: spaceminerpb.TravelMode_TRAVEL_MODE_AUTOPILOT, SavedDestinationId: "live"})
	if reconnected.SelectedSaved != nil || reconnected.OrdinaryDestination != nil || reconnected.ActiveAutopilot == nil || reconnected.ActiveAutopilot.X != 5 {
		t.Fatalf("reconnected presentation resumed stale client input: %+v", reconnected)
	}
}

func TestDestinationInputWorldGestureCrossesInteractiveRegionsAtBoundedRate(t *testing.T) {
	input := NewDestinationInput()
	now := time.Unix(1, 0)
	if _, sent := input.Update(true, true, movement.Point{X: 1}, false, now); !sent {
		t.Fatal("press did not send")
	}
	if _, sent := input.Update(false, true, movement.Point{X: 2}, true, now.Add(50*time.Millisecond)); sent {
		t.Fatal("sent before the 100ms publication interval")
	}
	if point, sent := input.Update(false, true, movement.Point{X: 2}, true, now.Add(100*time.Millisecond)); !sent || point.X != 2 {
		t.Fatalf("world-owned drag paused over interactive region: point=%+v sent=%v", point, sent)
	}
	if point, sent := input.Update(false, true, movement.Point{X: 3}, false, now.Add(200*time.Millisecond)); !sent || point.X != 3 {
		t.Fatalf("world-owned drag did not continue after interactive region: point=%+v sent=%v", point, sent)
	}
	if _, sent := input.Update(false, false, movement.Point{X: 3}, false, now.Add(1500*time.Millisecond)); sent {
		t.Fatal("release republished an unchanged destination")
	}
}

func TestDestinationInputReleasePublishesFinalPredictedDestination(t *testing.T) {
	input := NewDestinationInput()
	now := time.Unix(1, 0)
	if _, sent := input.Update(true, true, movement.Point{X: 1}, false, now); !sent {
		t.Fatal("press did not send")
	}
	final := movement.Point{X: 1.24, Y: 0.06}
	if _, sent := input.Update(false, true, final, false, now.Add(50*time.Millisecond)); sent {
		t.Fatal("held update bypassed publication interval")
	}
	point, sent := input.Update(false, false, final, false, now.Add(51*time.Millisecond))
	want := movement.Point{X: 1.2, Y: 0.1}
	if !sent || point != want {
		t.Fatalf("release publication = %+v, sent=%v; want canonical final destination %+v", point, sent, want)
	}
	if input.Predicting() {
		t.Fatal("release retained world gesture ownership")
	}
}

func TestDestinationInputPressStartedOnInteractiveTargetNeverBecomesWorldMovement(t *testing.T) {
	input := NewDestinationInput()
	now := time.Unix(1, 0)
	if _, sent := input.Update(true, true, movement.Point{X: 1}, true, now); sent {
		t.Fatal("interactive press leaked to world")
	}
	for step, interactive := range []bool{false, true, false} {
		if _, sent := input.Update(false, true, movement.Point{X: float64(step + 2)}, interactive, now.Add(time.Duration(step+1)*time.Second)); sent {
			t.Fatalf("interactive-owned gesture became world movement at step %d", step)
		}
	}
	if _, sent := input.Update(false, false, movement.Point{}, false, now.Add(4*time.Second)); sent {
		t.Fatal("release sent movement")
	}
	if point, sent := input.Update(true, true, movement.Point{X: 5}, false, now.Add(5*time.Second)); !sent || point.X != 5 {
		t.Fatalf("release did not clear ownership for next press: point=%+v sent=%v", point, sent)
	}
}

func TestDestinationInputInteractivePressReplacesStaleWorldOwnership(t *testing.T) {
	input := NewDestinationInput()
	now := time.Unix(1, 0)
	if _, sent := input.Update(true, true, movement.Point{X: 1}, false, now); !sent {
		t.Fatal("world press did not send")
	}
	if _, sent := input.Update(true, true, movement.Point{X: 2}, true, now.Add(time.Second)); sent {
		t.Fatal("interactive press sent movement")
	}
	if _, sent := input.Update(false, true, movement.Point{X: 3}, false, now.Add(2*time.Second)); sent {
		t.Fatal("interactive-owned gesture inherited stale world ownership")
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

func TestFlightKeepsLocalPredictionForSmallDrift(t *testing.T) {
	now := time.Unix(1, 0)
	flight := NewAuthoritativeFlight(movement.State{Position: movement.Point{X: 10}, Destination: movement.Point{X: 10}, UpdatedAt: now}, now)
	if !flight.ApplyAuthoritative(movement.State{Position: movement.Point{X: 11}, Destination: movement.Point{X: 100}, Speed: 120, UpdatedAt: now.Add(time.Second)}, now.Add(time.Second)) {
		t.Fatal("authoritative update was rejected")
	}
	if flight.State.Position.X != 10 {
		t.Fatalf("small drift moved position to %v, want local position kept", flight.State.Position.X)
	}
	if flight.State.Destination.X != 100 {
		t.Fatalf("destination was not updated to %+v", flight.State.Destination)
	}
}

func TestLocalAuthoritativeIdleUsesServerPositionWithoutStopOnlyEase(t *testing.T) {
	now := time.Unix(1, 0)
	flight := NewAuthoritativeFlight(movement.State{Position: movement.Point{X: 10}, Destination: movement.Point{X: 100}, Speed: 120, UpdatedAt: now}, now)
	deliveredAt := now.Add(100 * time.Millisecond)
	if !flight.ApplyAuthoritative(movement.State{Position: movement.Point{X: 18}, Destination: movement.Point{X: 18}, UpdatedAt: deliveredAt}, deliveredAt) {
		t.Fatal("authoritative idle update was rejected")
	}
	if flight.State.Position.X != 18 || flight.State.Speed != 0 {
		t.Fatalf("local idle state = %+v, want authoritative position 18 and zero speed", flight.State)
	}
	if got := flight.PresentedAt(deliveredAt).Position.X; got != 18 {
		t.Fatalf("arrival presentation retained stop-only correction at %v", got)
	}
}

func TestRemoteAuthoritativeIdleToleratesSmallVisualDrift(t *testing.T) {
	now := time.Unix(1, 0)
	flight := NewAuthoritativeFlight(movement.State{Position: movement.Point{X: 10}, Destination: movement.Point{X: 100}, Speed: 120, UpdatedAt: now}, now)
	deliveredAt := now.Add(100 * time.Millisecond)
	if !flight.ApplyRemoteAuthoritative(movement.State{Position: movement.Point{X: 18}, Destination: movement.Point{X: 18}, UpdatedAt: deliveredAt}, deliveredAt) {
		t.Fatal("remote idle update was rejected")
	}
	if flight.State.Position.X == 18 || flight.State.Speed != 0 {
		t.Fatalf("remote idle state = %+v, want a stationary presentation without a small snap", flight.State)
	}
}

func TestFlightSnapsOnSevereDrift(t *testing.T) {
	now := time.Unix(1, 0)
	flight := NewAuthoritativeFlight(movement.State{Position: movement.Point{}, Speed: 1, UpdatedAt: now}, now)
	if !flight.ApplyAuthoritative(movement.State{Position: movement.Point{X: 120}, UpdatedAt: now.Add(time.Second)}, now.Add(time.Second)) {
		t.Fatal("authoritative update was rejected")
	}
	if flight.State.Position.X != 120 {
		t.Fatalf("severe correction = %v", flight.State.Position.X)
	}
}

func TestFlightReconcilesModerateDrift(t *testing.T) {
	now := time.Unix(1, 0)
	flight := NewAuthoritativeFlight(movement.State{Position: movement.Point{}, Speed: 1, UpdatedAt: now}, now)
	if !flight.ApplyAuthoritative(movement.State{Position: movement.Point{X: 50}, Speed: 1, UpdatedAt: now.Add(time.Second)}, now.Add(time.Second)) {
		t.Fatal("authoritative update was rejected")
	}
	if math.Abs(flight.State.Position.X-5) > 0.001 {
		t.Fatalf("moderate correction = %v, want 10%% toward 50", flight.State.Position.X)
	}
}

func TestRemoteMovementStartDoesNotTeleportToDestination(t *testing.T) {
	serverIdleAt := time.Unix(10, 0)
	for _, clientIdleAt := range []time.Time{time.Unix(-10_000, 0), time.Unix(10_000, 0)} {
		flight := NewAuthoritativeFlight(movement.State{
			Position: movement.Point{X: 40}, Destination: movement.Point{X: 40}, UpdatedAt: serverIdleAt,
		}, clientIdleAt)
		serverStartedAt := serverIdleAt.Add(time.Second)
		clientDeliveredAt := clientIdleAt.Add(1100 * time.Millisecond)
		destination := movement.Point{X: 1000}
		if !flight.ApplyRemoteAuthoritative(movement.State{
			Position: movement.Point{X: 40}, Destination: destination, Speed: 120, UpdatedAt: serverStartedAt,
		}, clientDeliveredAt) {
			t.Fatal("new movement start was rejected")
		}
		got := flight.State.Position.X
		if got == destination.X {
			t.Fatalf("client clock %s: movement-start delivery teleported to destination", clientIdleAt)
		}
		if got != 40 {
			t.Fatalf("client clock %s: remote ship jumped from idle position, got %v want 40", clientIdleAt, got)
		}
		if flight.State.Destination != destination || flight.State.Speed != 120 {
			t.Fatalf("client clock %s: remote intent not applied", clientIdleAt)
		}
	}
}

func TestRemoteMovementFollowsLatestIntent(t *testing.T) {
	startedAt := time.Unix(20, 0)
	flight := NewAuthoritativeFlight(movement.State{
		Position: movement.Point{}, Destination: movement.Point{X: 1000}, Speed: 120, UpdatedAt: startedAt,
	}, startedAt)
	firstDelivery := startedAt.Add(100 * time.Millisecond)
	firstPosition := flight.State.At(firstDelivery).Position.X
	updateAt := startedAt.Add(200 * time.Millisecond)
	newerDestination := movement.Point{X: 500}
	if !flight.ApplyRemoteAuthoritative(movement.State{
		Position: movement.Point{X: 24}, Destination: newerDestination, Speed: 120, UpdatedAt: updateAt,
	}, updateAt.Add(100*time.Millisecond)) {
		t.Fatal("newer movement state was rejected")
	}
	secondPosition := flight.State.Position.X
	laterPosition := flight.State.At(updateAt.Add(200 * time.Millisecond)).Position.X
	if firstPosition > secondPosition || secondPosition > laterPosition {
		t.Fatalf("trajectory rewound: first=%v second=%v later=%v", firstPosition, secondPosition, laterPosition)
	}
	if flight.State.Destination != newerDestination {
		t.Fatalf("second destination = %+v, want %+v", flight.State.Destination, newerDestination)
	}
}

func TestStaleAuthoritativeMovementCannotReplaceNewerState(t *testing.T) {
	startedAt := time.Unix(30, 0)
	flight := NewAuthoritativeFlight(movement.State{
		Position: movement.Point{}, Destination: movement.Point{X: 100}, Speed: 120, UpdatedAt: startedAt,
	}, startedAt)
	newerAt := startedAt.Add(time.Second)
	newerDestination := movement.Point{X: 500}
	if !flight.ApplyRemoteAuthoritative(movement.State{
		Position: movement.Point{X: 100}, Destination: newerDestination, Speed: 120, UpdatedAt: newerAt,
	}, newerAt) {
		t.Fatal("newer state was rejected")
	}
	staleAt := startedAt.Add(500 * time.Millisecond)
	if flight.ApplyRemoteAuthoritative(movement.State{
		Position: movement.Point{X: 50}, Destination: movement.Point{X: -500}, Speed: 120, UpdatedAt: staleAt,
	}, newerAt.Add(time.Second)) {
		t.Fatalf("stale state at %s was accepted", staleAt)
	}
	if flight.State.Destination != newerDestination {
		t.Fatalf("stale state replaced destination with %+v", flight.State.Destination)
	}
	equalTimestampDestination := movement.Point{X: 750}
	if !flight.ApplyRemoteAuthoritative(movement.State{
		Position: movement.Point{X: 100}, Destination: equalTimestampDestination, Speed: 120, UpdatedAt: newerAt,
	}, newerAt) {
		t.Fatal("later-delivered state with the same wire timestamp was rejected")
	}
	if flight.State.Destination != equalTimestampDestination {
		t.Fatalf("equal-timestamp state destination = %+v, want %+v", flight.State.Destination, equalTimestampDestination)
	}
}

func TestSevereRemoteIdleDivergenceStillCorrectsDecisively(t *testing.T) {
	startedAt := time.Unix(400, 0)
	destination := movement.Point{X: 10_000}
	flight := NewAuthoritativeFlight(movement.State{
		Destination: destination, Speed: 1, UpdatedAt: startedAt,
	}, startedAt)

	// Simulate a remote ship that missed an arrival update and is still
	// predicting travel. The authoritative idle state is far from the
	// predicted position -- this must snap, not drift gradually.
	deliveredAt := startedAt.Add(time.Second)
	if !flight.ApplyRemoteAuthoritative(movement.State{
		Position: destination, Destination: destination, UpdatedAt: deliveredAt,
	}, deliveredAt) {
		t.Fatal("severe authoritative idle correction was rejected")
	}
	if got := flight.State.Position; got != destination {
		t.Fatalf("severe idle divergence = %+v, want decisive correction to %+v", got, destination)
	}
	if flight.State.Speed != 0 {
		t.Fatalf("severe idle correction left speed = %v, want 0", flight.State.Speed)
	}
}

func TestRemoteRenderingRemainsFrameDrivenDuringRapidDestinationReplacement(t *testing.T) {
	// Modest adverse-network profile: 100 ms nominal one-way latency with
	// up to 25 ms jitter (80-125 ms deliveries), 120 FPS rendering, and
	// intent replacement at the 100 ms held-LMB cadence.
	latencies := []time.Duration{
		100 * time.Millisecond,
		125 * time.Millisecond,
		80 * time.Millisecond,
		115 * time.Millisecond,
		90 * time.Millisecond,
	}
	for _, speed := range []float64{120, 420} {
		t.Run(fmt.Sprintf("%.0f_game_units_per_second", speed), func(t *testing.T) {
			serverStart := time.Unix(100, 0)
			clientStart := time.Unix(10_000, 0)
			flight := NewAuthoritativeFlight(movement.State{
				Position: movement.Point{}, Destination: movement.Point{}, UpdatedAt: serverStart,
			}, clientStart.Add(100*time.Millisecond))

			type delivery struct {
				at    time.Time
				state movement.State
			}
			server := movement.State{Position: movement.Point{}, Destination: movement.Point{}, UpdatedAt: serverStart}
			deliveries := make([]delivery, 0, len(latencies))
			intentInterval := 100 * time.Millisecond
			for index, latency := range latencies {
				intentAt := serverStart.Add(time.Duration(index+1) * intentInterval)
				server = server.At(intentAt)
				destinationX := 1000.0
				if index%2 != 0 {
					destinationX = -1000
				}
				server.Destination = movement.Point{X: destinationX}
				server.Speed = speed
				server.UpdatedAt = intentAt
				deliveries = append(deliveries, delivery{
					at:    clientStart.Add(time.Duration(index+1)*intentInterval + latency),
					state: server,
				})
			}

			const renderFPS = 120
			frameStep := time.Second / renderFPS
			end := clientStart.Add(4500 * time.Millisecond)
			previousPosition := flight.RemoteAt(clientStart).Position.X
			renderedFrames, movingFrames := 0, 0
			nextDelivery := 0
			for now := clientStart.Add(frameStep); !now.After(end); now = now.Add(frameStep) {
				for nextDelivery < len(deliveries) && !deliveries[nextDelivery].at.After(now) {
					before := flight.RemoteAt(deliveries[nextDelivery].at)
					if !flight.ApplyRemoteAuthoritative(deliveries[nextDelivery].state, deliveries[nextDelivery].at) {
						t.Fatalf("delivery %d was rejected", nextDelivery)
					}
					after := flight.RemoteAt(deliveries[nextDelivery].at)
					// Under the three-bucket model a delivery can adjust the
					// position up to SevereDrift for a snap or 10% of drift
					// for gradual reconcile. Only a teleport beyond the snap
					// threshold is a bug.
					deliveryJump := math.Abs(after.Position.X - before.Position.X)
					if deliveryJump > SevereDrift+1e-9 {
						t.Fatalf("delivery %d jumped rendered position by %.3f, want <= %.3f: before=%v after=%v", nextDelivery, deliveryJump, SevereDrift, before.Position.X, after.Position.X)
					}
					nextDelivery++
				}

				rendered := flight.RemoteAt(now)
				frameDist := math.Abs(rendered.Position.X - previousPosition)
				maxFrameDist := speed*frameStep.Seconds() + SevereDrift + 1e-9
				if frameDist > maxFrameDist {
					t.Fatalf("frame %d distance = %.3f, want <= %.3f (speed=%.0f)", renderedFrames, frameDist, maxFrameDist, speed)
				}
				if frameDist > 1e-9 {
					movingFrames++
				}
				previousPosition = rendered.Position.X
				renderedFrames++
			}
			if nextDelivery != len(deliveries) {
				t.Fatalf("accepted = %d, want %d", nextDelivery, len(deliveries))
			}
			if renderedFrames <= len(deliveries)*2 {
				t.Fatalf("rendered frames = %d, intents = %d; remote cadence remained tied to publication", renderedFrames, len(deliveries))
			}
			if movingFrames <= len(deliveries)*2 {
				t.Fatalf("moving inter-delivery frames = %d, intents = %d; remote travel stepped only at publication", movingFrames, len(deliveries))
			}
			if got := flight.State.Destination; got != deliveries[len(deliveries)-1].state.Destination {
				t.Fatalf("latest destination = %+v, want %+v", got, deliveries[len(deliveries)-1].state.Destination)
			}
		})
	}
}
