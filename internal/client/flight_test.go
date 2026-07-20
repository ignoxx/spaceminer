package client

import (
	"fmt"
	"math"
	"testing"
	"time"

	"github.com/ignoxx/spaceminer/internal/exploration"
	"github.com/ignoxx/spaceminer/internal/movement"
	"github.com/ignoxx/spaceminer/internal/session"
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

func TestDestinationInputWorldGestureCrossesInteractiveRegionsAtBoundedRate(t *testing.T) {
	input := NewDestinationInput()
	now := time.Unix(1, 0)
	if _, sent := input.Update(true, true, movement.Point{X: 1}, false, now); !sent {
		t.Fatal("press did not send")
	}
	if _, sent := input.Update(false, true, movement.Point{X: 2}, true, now.Add(50*time.Millisecond)); sent {
		t.Fatal("sent above 10 Hz")
	}
	if point, sent := input.Update(false, true, movement.Point{X: 2}, true, now.Add(100*time.Millisecond)); !sent || point.X != 2 {
		t.Fatalf("world-owned drag paused over interactive region: point=%+v sent=%v", point, sent)
	}
	if point, sent := input.Update(false, true, movement.Point{X: 3}, false, now.Add(200*time.Millisecond)); !sent || point.X != 3 {
		t.Fatalf("world-owned drag did not continue after interactive region: point=%+v sent=%v", point, sent)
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
		if !flight.ApplyRemoteAuthoritative(movement.State{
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
	if !flight.ApplyRemoteAuthoritative(movement.State{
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

func TestRemoteMovementStartDoesNotRewindPreviouslyRenderedPosition(t *testing.T) {
	idleAt := time.Unix(40, 0)
	flight := NewAuthoritativeFlight(movement.State{
		Position: movement.Point{X: 12}, Destination: movement.Point{X: 12}, UpdatedAt: idleAt,
	}, idleAt)
	startedAt := idleAt.Add(time.Second)
	if !flight.ApplyRemoteAuthoritative(movement.State{
		Position: movement.Point{X: 10}, Destination: movement.Point{X: 1000}, Speed: 120, UpdatedAt: startedAt,
	}, startedAt) {
		t.Fatal("movement start was rejected")
	}
	if got := flight.RemoteAt(startedAt).Position.X; got != 12 {
		t.Fatalf("movement start rewound rendered position to %v", got)
	}
	if got := flight.RemoteAt(startedAt.Add(100 * time.Millisecond)).Position.X; got <= 12 || got >= 1000 {
		t.Fatalf("movement after start = %v, want forward travel without destination jump", got)
	}
}

func TestRemoteMovementStartCorrectsSevereForwardDivergence(t *testing.T) {
	serverIdleAt := time.Unix(50, 0)
	clientIdleAt := time.Unix(5000, 0)
	flight := NewAuthoritativeFlight(movement.State{
		Position: movement.Point{X: 900}, Destination: movement.Point{X: 900}, UpdatedAt: serverIdleAt,
	}, clientIdleAt)
	if !flight.ApplyRemoteAuthoritative(movement.State{
		Position: movement.Point{}, Destination: movement.Point{X: 1000}, Speed: 120, UpdatedAt: serverIdleAt.Add(time.Second),
	}, clientIdleAt.Add(1100*time.Millisecond)) {
		t.Fatal("movement start was rejected")
	}
	if got := flight.State.Position.X; got != 12 {
		t.Fatalf("severe forward divergence retained stale rendered position %v, want decisive correction to 12", got)
	}
}

func TestLocalServerInitiatedMovementStartKeepsReceiveTimeAnchor(t *testing.T) {
	serverIdleAt := time.Unix(60, 0)
	clientIdleAt := time.Unix(60_000, 0)
	flight := NewAuthoritativeFlight(movement.State{
		Position: movement.Point{X: 10}, Destination: movement.Point{X: 10}, UpdatedAt: serverIdleAt,
	}, clientIdleAt)
	startedAt := serverIdleAt.Add(10 * time.Second)
	deliveredAt := clientIdleAt.Add(10*time.Second + 100*time.Millisecond)
	if !flight.ApplyAuthoritative(movement.State{
		Position: movement.Point{X: 10}, Destination: movement.Point{X: 1000}, Speed: 120, UpdatedAt: startedAt,
	}, deliveredAt) {
		t.Fatal("server-initiated local movement start was rejected")
	}
	if got := flight.State.Position.X; got != 22 {
		t.Fatalf("local movement start = %v, want receive-time reconstruction at 22", got)
	}
	if got := flight.State.At(deliveredAt.Add(time.Second / 120)).Position.X; got < 22 || got > 24 {
		t.Fatalf("next rendered frame = %v, want one frame of travel from receive-time anchor", got)
	}
}

func TestRemoteRenderingRemainsFrameDrivenDuringRapidDestinationReplacement(t *testing.T) {
	// This is the modest adverse-network profile documented in
	// docs/remote-movement-interpolation.md: 100 ms nominal one-way latency,
	// bounded to 80-125 ms by representative jitter.
	latencies := []time.Duration{
		100 * time.Millisecond,
		125 * time.Millisecond,
		80 * time.Millisecond,
		115 * time.Millisecond,
		90 * time.Millisecond,
	}
	publicContentShips := []session.ShipDefinition{
		{ID: "starter", Speed: 120},
		{ID: "fast-explorer", Speed: 420},
	}
	for _, ship := range publicContentShips {
		t.Run(fmt.Sprintf("%s_%.0f_game_units_per_second", ship.ID, ship.Speed), func(t *testing.T) {
			speed := ship.Speed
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
			for index, latency := range latencies {
				intentAt := serverStart.Add(time.Duration(index+1) * 100 * time.Millisecond)
				server = server.At(intentAt)
				destinationX := 1000.0
				if index%2 != 0 {
					destinationX = -1000
				}
				server.Destination = movement.Point{X: destinationX}
				server.Speed = speed
				server.UpdatedAt = intentAt
				deliveries = append(deliveries, delivery{
					at:    clientStart.Add(time.Duration(index+1)*100*time.Millisecond + latency),
					state: server,
				})
			}

			const renderFPS = 120
			frameStep := time.Second / renderFPS
			end := clientStart.Add(800 * time.Millisecond)
			previous := flight.RemoteAt(clientStart)
			renderedFrames, movingInterdeliveryFrames, accepted := 0, 0, 0
			nextDelivery := 0
			for now := clientStart.Add(frameStep); !now.After(end); now = now.Add(frameStep) {
				deliveredThisFrame := false
				for nextDelivery < len(deliveries) && !deliveries[nextDelivery].at.After(now) {
					before := flight.RemoteAt(deliveries[nextDelivery].at)
					if !flight.ApplyRemoteAuthoritative(deliveries[nextDelivery].state, deliveries[nextDelivery].at) {
						t.Fatalf("delivery %d was rejected", nextDelivery)
					}
					after := flight.RemoteAt(deliveries[nextDelivery].at)
					if distanceBetween(before.Position, after.Position) > 1e-9 {
						t.Fatalf("delivery %d rewound or jumped rendered position: before=%+v after=%+v", nextDelivery, before.Position, after.Position)
					}
					accepted++
					nextDelivery++
					deliveredThisFrame = true
				}

				rendered := flight.RemoteAt(now)
				frameDistance := distanceBetween(previous.Position, rendered.Position)
				// The bound includes ordinary ship travel plus the maximum
				// correction permitted in one rendered frame.
				maxFrameDistance := (speed+MaximumRemoteCorrectionSpeed)*frameStep.Seconds() + 1e-9
				if frameDistance > maxFrameDistance {
					t.Fatalf("frame %d correction distance = %.3f, want <= %.3f", renderedFrames, frameDistance, maxFrameDistance)
				}
				if !deliveredThisFrame && frameDistance > 1e-9 {
					movingInterdeliveryFrames++
				}
				previous = rendered
				renderedFrames++
			}
			if accepted != len(deliveries) {
				t.Fatalf("accepted movement intents = %d, want %d", accepted, len(deliveries))
			}
			if renderedFrames <= accepted*10 {
				t.Fatalf("rendered frames = %d, intents = %d; remote cadence remained tied to publication", renderedFrames, accepted)
			}
			if movingInterdeliveryFrames <= accepted*5 {
				t.Fatalf("moving inter-delivery frames = %d, intents = %d; remote travel stepped only at publication", movingInterdeliveryFrames, accepted)
			}
			if got, want := flight.State.Destination, deliveries[len(deliveries)-1].state.Destination; got != want {
				t.Fatalf("latest destination = %+v, want %+v", got, want)
			}
		})
	}
}

func TestRemoteArrivalAfterHeldRetargetingSettlesWithoutReleaseSnap(t *testing.T) {
	// Releasing LMB publishes no stop intent. The last destination remains
	// authoritative and eventually produces an idle arrival update. Exercise a
	// reversal just before release so that update arrives while a substantial
	// presentation correction is still settling.
	for _, speed := range []float64{120, 420} {
		t.Run(fmt.Sprintf("speed_%.0f_game_units_per_second", speed), func(t *testing.T) {
			serverStart := time.Unix(300, 0)
			clientStart := time.Unix(30_000, 0)
			flight := NewAuthoritativeFlight(movement.State{
				Destination: movement.Point{X: 1000}, Speed: speed, UpdatedAt: serverStart,
			}, clientStart)

			retargetedAt := serverStart.Add(100 * time.Millisecond)
			retargetedPosition := speed * .1
			finalDestination := movement.Point{X: retargetedPosition - speed*.15}
			retargetDeliveredAt := clientStart.Add(225 * time.Millisecond)
			if !flight.ApplyRemoteAuthoritative(movement.State{
				Position: movement.Point{X: retargetedPosition}, Destination: finalDestination,
				Speed: speed, UpdatedAt: retargetedAt,
			}, retargetDeliveredAt) {
				t.Fatal("held-LMB retarget was rejected")
			}

			arrivedAt := retargetedAt.Add(150 * time.Millisecond)
			arrivalDeliveredAt := clientStart.Add(350 * time.Millisecond)
			beforeArrival := flight.RemoteAt(arrivalDeliveredAt)
			if distanceBetween(beforeArrival.Position, finalDestination) < ModerateCorrectionDistance {
				t.Fatalf("test did not retain a visible pre-arrival correction: position=%+v destination=%+v", beforeArrival.Position, finalDestination)
			}
			if !flight.ApplyRemoteAuthoritative(movement.State{
				Position: finalDestination, Destination: finalDestination, UpdatedAt: arrivedAt,
			}, arrivalDeliveredAt) {
				t.Fatal("authoritative arrival was rejected")
			}
			afterArrival := flight.RemoteAt(arrivalDeliveredAt)
			if distanceBetween(beforeArrival.Position, afterArrival.Position) > 1e-9 {
				t.Fatalf("arrival snapped on release: before=%+v after=%+v", beforeArrival.Position, afterArrival.Position)
			}
			if flight.State.Speed != 0 || flight.State.Position != finalDestination {
				t.Fatalf("authoritative arrival was not applied immediately: %+v", flight.State)
			}

			const renderFPS = 120
			frameStep := time.Second / renderFPS
			previous := afterArrival
			for frame := 1; frame <= renderFPS; frame++ {
				now := arrivalDeliveredAt.Add(time.Duration(frame) * frameStep)
				rendered := flight.RemoteAt(now)
				frameDistance := distanceBetween(previous.Position, rendered.Position)
				maxFrameDistance := MaximumRemoteCorrectionSpeed*frameStep.Seconds() + 1e-9
				if frameDistance > maxFrameDistance {
					t.Fatalf("arrival correction frame %d distance = %.3f, want <= %.3f", frame, frameDistance, maxFrameDistance)
				}
				previous = rendered
			}
			if distanceBetween(previous.Position, finalDestination) > 1e-9 {
				t.Fatalf("remote visual did not settle at arrival: got=%+v want=%+v", previous.Position, finalDestination)
			}
		})
	}
}

func TestSevereRemoteIdleDivergenceStillCorrectsDecisively(t *testing.T) {
	startedAt := time.Unix(400, 0)
	destination := movement.Point{X: 10_000}
	flight := NewAuthoritativeFlight(movement.State{
		Destination: destination, Speed: 1, UpdatedAt: startedAt,
	}, startedAt)

	deliveredAt := startedAt.Add(time.Second)
	if !flight.ApplyRemoteAuthoritative(movement.State{
		Position: destination, Destination: destination, UpdatedAt: deliveredAt,
	}, deliveredAt) {
		t.Fatal("severe authoritative idle correction was rejected")
	}
	if got := flight.RemoteAt(deliveredAt).Position; got != destination {
		t.Fatalf("severe idle divergence remained visually stale at %+v, want decisive correction to %+v", got, destination)
	}
}

func TestStaleDeliveryDuringRemoteInterpolationCannotRewindOrReplaceDestination(t *testing.T) {
	serverAt := time.Unix(200, 0)
	clientAt := time.Unix(20_000, 0)
	flight := NewAuthoritativeFlight(movement.State{
		Position: movement.Point{}, Destination: movement.Point{X: 1000}, Speed: 420, UpdatedAt: serverAt,
	}, clientAt)

	newerAt := serverAt.Add(200 * time.Millisecond)
	newerDeliveredAt := clientAt.Add(300 * time.Millisecond)
	newer := movement.State{
		Position: movement.Point{X: 84}, Destination: movement.Point{X: -1000}, Speed: 420, UpdatedAt: newerAt,
	}
	if !flight.ApplyRemoteAuthoritative(newer, newerDeliveredAt) {
		t.Fatal("newer destination was rejected")
	}
	beforeStale := flight.RemoteAt(newerDeliveredAt.Add(50 * time.Millisecond))
	stale := movement.State{
		Position: movement.Point{X: 42}, Destination: movement.Point{X: 2000}, Speed: 420,
		UpdatedAt: serverAt.Add(100 * time.Millisecond),
	}
	if flight.ApplyRemoteAuthoritative(stale, newerDeliveredAt.Add(50*time.Millisecond)) {
		t.Fatal("stale movement was accepted during interpolation")
	}
	afterStale := flight.RemoteAt(newerDeliveredAt.Add(50 * time.Millisecond))
	if distanceBetween(beforeStale.Position, afterStale.Position) > 1e-9 {
		t.Fatalf("stale delivery changed rendered position: before=%+v after=%+v", beforeStale.Position, afterStale.Position)
	}
	if flight.State.Destination != newer.Destination {
		t.Fatalf("stale delivery replaced destination with %+v", flight.State.Destination)
	}
}

func distanceBetween(a, b movement.Point) float64 {
	return math.Hypot(a.X-b.X, a.Y-b.Y)
}
