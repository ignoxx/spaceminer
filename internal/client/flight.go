package client

import (
	"math"
	"time"

	"github.com/ignoxx/spaceminer/internal/exploration"
	"github.com/ignoxx/spaceminer/internal/movement"
	spaceminerpb "github.com/ignoxx/spaceminer/proto/spaceminer/v1"
)

// TravelPresentation keeps personal-map selection separate from authoritative
// movement. A new connection starts with no selection and derives active
// travel only from server movement state.
type TravelPresentation struct {
	SelectedSaved       *exploration.SavedCoordinate
	ActiveAutopilot     *movement.Point
	OrdinaryDestination *movement.Point
}

func (p *TravelPresentation) SelectSaved(personalMap exploration.Map, id string) bool {
	saved, ok := personalMap.SavedCoordinates()[id]
	if !ok {
		return false
	}
	copy := saved
	p.SelectedSaved = &copy
	return true
}

func (p *TravelPresentation) ApplyAuthoritative(update *spaceminerpb.MovementUpdate) {
	p.ActiveAutopilot, p.OrdinaryDestination = nil, nil
	if update == nil || !update.Moving || update.Destination == nil {
		return
	}
	destination := movement.Dequantize(update.Destination.X, update.Destination.Y)
	if update.TravelMode == spaceminerpb.TravelMode_TRAVEL_MODE_AUTOPILOT {
		p.ActiveAutopilot = &destination
		return
	}
	p.OrdinaryDestination = &destination
}

const (
	// ToleratedDrift keeps local prediction feel for small authoritative
	// differences, including ordinary latency at faster ship speeds. The intent
	// is updated without moving the rendered ship.
	//
	// At 420 gu/s the ship covers 8.4 units per 100 ms tick. The 100 ms intent
	// cadence means an authoritative state can be up to 42 units of analytical
	// progress ahead. ToleratedDrift is set well below that so only ordinary
	// latency (50-150 ms one way) and the first few frames after arrival land
	// in the tolerated branch. Gradual reconcile absorbs the larger gaps from
	// recovery and stale state without snapping.
	ToleratedDrift = 20.0
	// SevereDrift snaps the ship when divergence is clearly wrong (recovery,
	// reconnect, or a large latency spike). At 100 units the position is
	// visibly disconnected from the continuous trajectory and a gradual
	// reconcile would be more distracting than a clean snap.
	SevereDrift = 100.0
	// ArrivalCorrectionDuration removes final prediction error as a short
	// presentation-only ease while gameplay uses authoritative idle state.
	ArrivalCorrectionDuration = 180 * time.Millisecond
)

// Flight is a client-side movement representation. It advances analytically
// between authoritative intents and reconciles only slightly when the
// authoritative position differs from the locally predicted one.
type Flight struct {
	State              movement.State
	lastAuthoritative  time.Time
	presentationOffset movement.Point
	offsetUpdatedAt    time.Time
	diagnostics        flightDiagnostics
}

func NewAuthoritativeFlight(state movement.State, receivedAt time.Time) *Flight {
	authoritativeAt := state.UpdatedAt
	state.UpdatedAt = receivedAt
	return &Flight{State: state, lastAuthoritative: authoritativeAt}
}

// Predict applies a local movement intent immediately.
func (f *Flight) Predict(destination movement.Point, speed float64, now time.Time) {
	f.State = f.PresentedAt(now)
	f.presentationOffset = movement.Point{}
	f.offsetUpdatedAt = time.Time{}
	f.State.Destination, f.State.Speed, f.State.UpdatedAt = destination, speed, now
}

// PresentedAt returns frame-time state with any presentation-only arrival
// correction eased out. State itself becomes authoritative immediately.
func (f *Flight) PresentedAt(now time.Time) movement.State {
	state := f.State.At(now)
	if f.offsetUpdatedAt.IsZero() {
		return state
	}
	elapsed := now.Sub(f.offsetUpdatedAt)
	if elapsed >= ArrivalCorrectionDuration {
		return state
	}
	remaining := 1 - max(0, elapsed.Seconds())/ArrivalCorrectionDuration.Seconds()
	state.Position.X += f.presentationOffset.X * remaining
	state.Position.Y += f.presentationOffset.Y * remaining
	return state
}

// RemoteAt is retained as the remote-ship presentation API.
func (f *Flight) RemoteAt(now time.Time) movement.State { return f.PresentedAt(now) }

// ApplyAuthoritative accepts a newer authoritative movement state for the local
// ship. Local prediction is preserved when drift is small and reconciled
// gently for moderate drift; only severe drift causes a snap.
func (f *Flight) ApplyAuthoritative(authoritative movement.State, receivedAt time.Time) bool {
	return f.apply(authoritative, receivedAt, false)
}

// ApplyRemoteAuthoritative accepts a newer authoritative movement state for a
// remote ship. Remote ships simply follow the latest intent with minimal
// correction because exact position matching is not required for the MVP.
func (f *Flight) ApplyRemoteAuthoritative(authoritative movement.State, receivedAt time.Time) bool {
	return f.apply(authoritative, receivedAt, true)
}

func (f *Flight) apply(authoritative movement.State, receivedAt time.Time, remote bool) bool {
	// WebSocket delivery is ordered, while authoritative timestamps have
	// millisecond wire precision. Equal timestamps can therefore represent
	// distinct states in their authoritative delivery order; only an older
	// timestamp proves that an update is stale.
	if !f.lastAuthoritative.IsZero() && authoritative.UpdatedAt.Before(f.lastAuthoritative) {
		return false
	}
	f.lastAuthoritative = authoritative.UpdatedAt

	local := f.State.At(receivedAt)
	presented := f.PresentedAt(receivedAt)
	drift := math.Hypot(local.Position.X-authoritative.Position.X, local.Position.Y-authoritative.Position.Y)

	// Treat the authoritative state as the truth at the moment it was received
	// and advance it locally from there. This keeps remote motion smooth even
	// when client and server clocks differ, which is acceptable because the
	// MVP does not require exact position matching.
	authoritative.UpdatedAt = receivedAt

	switch {
	case !remote && authoritative.Speed == 0 && drift < SevereDrift:
		// The controlled ship must agree with authoritative stationary gameplay
		// state. Preserve the current rendered position as a temporary offset so
		// the final arrival update does not visibly snap the ship and camera.
		f.State = authoritative
		f.presentationOffset = movement.Point{X: presented.Position.X - authoritative.Position.X, Y: presented.Position.Y - authoritative.Position.Y}
		f.offsetUpdatedAt = receivedAt
		f.recordCorrection(drift, 0, CorrectionArrivalEase)
	case drift < ToleratedDrift:
		// Keep the predicted position for a smooth local feel; just update
		// the destination and speed so the intent stays in sync.
		local.Destination = authoritative.Destination
		local.Speed = authoritative.Speed
		local.UpdatedAt = receivedAt
		f.State = local
		f.presentationOffset = movement.Point{}
		f.offsetUpdatedAt = time.Time{}
		f.recordCorrection(drift, 0, CorrectionTolerated)
	case drift >= SevereDrift:
		f.State = authoritative
		f.presentationOffset = movement.Point{}
		f.offsetUpdatedAt = time.Time{}
		f.recordCorrection(drift, drift, CorrectionSevereSnap)
	default:
		// Reconcile slightly without a visible jump.
		local.Position.X += (authoritative.Position.X - local.Position.X) * 0.1
		local.Position.Y += (authoritative.Position.Y - local.Position.Y) * 0.1
		local.Destination = authoritative.Destination
		local.Speed = authoritative.Speed
		local.UpdatedAt = receivedAt
		f.State = local
		f.presentationOffset = movement.Point{}
		f.offsetUpdatedAt = time.Time{}
		f.recordCorrection(drift, drift*0.1, CorrectionGradual)
	}
	return true
}

const (
	DestinationMinimumInterval = 100 * time.Millisecond
	DestinationMinimumChange   = 0.4
)

// DestinationInput captures ownership of an empty-world press until release. A
// gesture that starts on UI/entity never becomes world movement. A world-owned
// gesture ignores interactive regions crossed after the press until release.
type DestinationInput struct {
	held            bool
	last            movement.Point
	lastSent        time.Time
	MinimumChange   float64
	MinimumInterval time.Duration
}

func NewDestinationInput() DestinationInput {
	return DestinationInput{MinimumChange: DestinationMinimumChange, MinimumInterval: DestinationMinimumInterval}
}

// Predicting reports whether the current held gesture belongs to the world.
// Local steering uses this every frame; Update independently rate-limits the
// destinations published to the server.
func (i *DestinationInput) Predicting() bool {
	return i.held
}

func (i *DestinationInput) Update(pressed, down bool, world movement.Point, overInteractive bool, now time.Time) (movement.Point, bool) {
	if pressed {
		i.held = !overInteractive
		if !i.held {
			return movement.Point{}, false
		}
		i.last, i.lastSent = world, now
		return world, true
	}
	if !down {
		i.held = false
		return movement.Point{}, false
	}
	if !i.held || now.Sub(i.lastSent) < i.MinimumInterval {
		return movement.Point{}, false
	}
	return i.send(world, now)
}

func (i *DestinationInput) send(world movement.Point, now time.Time) (movement.Point, bool) {
	if !i.lastSent.IsZero() && math.Hypot(world.X-i.last.X, world.Y-i.last.Y) < i.MinimumChange {
		return movement.Point{}, false
	}
	i.last, i.lastSent = world, now
	return world, true
}
