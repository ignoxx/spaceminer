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
	saved, ok := personalMap.Destinations[id]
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
	ModerateCorrectionDistance = 2.0
	SevereCorrectionDistance   = 20.0
	// RemoteCorrectionDuration smooths a moderate authoritative correction
	// across multiple rendered frames. It is deliberately independent of the
	// 100 ms movement-intent publication interval. Larger corrections caused
	// by a destination replacement take longer so correction speed stays
	// bounded.
	RemoteCorrectionDuration     = 150 * time.Millisecond
	MaximumRemoteCorrectionSpeed = 420.0
)

type Flight struct {
	diagnostics       flightDiagnostics
	lastAuthoritative time.Time
	localTimeAnchor   time.Time
	renderOffset      movement.Point
	renderOffsetAt    time.Time
	renderOffsetFor   time.Duration
	serverTimeAnchor  time.Time
	State             movement.State
}

func NewAuthoritativeFlight(state movement.State, receivedAt time.Time) *Flight {
	serverTime := state.UpdatedAt
	state.UpdatedAt = receivedAt
	return &Flight{
		State: state, lastAuthoritative: serverTime,
		localTimeAnchor: receivedAt, serverTimeAnchor: serverTime,
	}
}

func (f *Flight) Predict(destination movement.Point, speed float64, now time.Time) {
	f.State = f.State.At(now)
	f.State.Destination, f.State.Speed, f.State.UpdatedAt = destination, speed, now
	f.clearRenderOffset()
}

// RemoteAt returns the frame-time presentation state for another player's
// ship. Authoritative travel continues analytically between movement events,
// while a moderate correction offset is removed over a bounded interval
// instead of being applied in one rendered frame.
func (f *Flight) RemoteAt(now time.Time) movement.State {
	state := f.State.At(now)
	if f.renderOffset == (movement.Point{}) {
		return state
	}
	factor := 1.0
	if f.renderOffsetFor > 0 {
		elapsed := now.Sub(f.renderOffsetAt)
		switch {
		case elapsed >= f.renderOffsetFor:
			return state
		case elapsed > 0:
			factor -= float64(elapsed) / float64(f.renderOffsetFor)
		}
	}
	state.Position.X += f.renderOffset.X * factor
	state.Position.Y += f.renderOffset.Y * factor
	return state
}

// ApplyAuthoritative accepts and anchors a movement state for the local ship.
// Local prediction keeps its existing correction policy and never consumes a
// remote-only presentation offset.
func (f *Flight) ApplyAuthoritative(authoritative movement.State, receivedAt time.Time) bool {
	return f.applyAuthoritative(authoritative, receivedAt, false)
}

// ApplyRemoteAuthoritative accepts only movement states newer than the last
// server state seen for this ship. A remote ship beginning travel is
// reconstructed from the authoritative start and timestamp, while retaining
// rendered continuity since the preceding state.
func (f *Flight) ApplyRemoteAuthoritative(authoritative movement.State, receivedAt time.Time) bool {
	return f.applyAuthoritative(authoritative, receivedAt, true)
}

func (f *Flight) applyAuthoritative(authoritative movement.State, receivedAt time.Time, remote bool) bool {
	// WebSocket delivery is ordered, while authoritative timestamps have
	// millisecond wire precision. Equal timestamps can therefore represent
	// distinct states in their authoritative delivery order; only an older
	// timestamp proves that an update is stale.
	if !f.lastAuthoritative.IsZero() && authoritative.UpdatedAt.Before(f.lastAuthoritative) {
		return false
	}
	if f.serverTimeAnchor.IsZero() {
		f.serverTimeAnchor, f.localTimeAnchor = authoritative.UpdatedAt, receivedAt
	}
	previous := f.State.At(receivedAt)
	rendered := previous
	if remote {
		rendered = f.RemoteAt(receivedAt)
	}
	f.lastAuthoritative = authoritative.UpdatedAt
	authoritative.UpdatedAt = f.localTimeAnchor.Add(authoritative.UpdatedAt.Sub(f.serverTimeAnchor))
	if previous.Speed <= 0 && authoritative.Speed > 0 {
		reconstructed := authoritative.At(receivedAt)
		reconstructed.Position = forwardPosition(previous.Position, reconstructed.Position, authoritative)
		reconstructed.UpdatedAt = receivedAt
		if remote {
			f.reconcileRemote(previous, rendered, reconstructed, receivedAt)
		} else {
			f.State = reconstructed
			f.clearRenderOffset()
		}
		return true
	}
	if !remote {
		f.Correct(authoritative, receivedAt)
		return true
	}
	f.reconcileRemote(previous, rendered, authoritative.At(receivedAt), receivedAt)
	return true
}

func (f *Flight) reconcileRemote(previousAtReceipt, rendered, server movement.State, now time.Time) {
	errorX := rendered.Position.X - server.Position.X
	errorY := rendered.Position.Y - server.Position.Y
	errorDistance := math.Hypot(errorX, errorY)
	destinationReplaced := previousAtReceipt.Speed > 0 && server.Speed > 0 && previousAtReceipt.Destination != server.Destination
	// f.State is intentionally still the raw prior authoritative state here;
	// previousAtReceipt is that trajectory advanced to the receive time.
	knownArrival := f.State.Speed > 0 && server.Speed == 0 &&
		previousAtReceipt.Position == server.Position && f.State.Destination == server.Destination &&
		server.Position == server.Destination
	f.State = server
	f.clearRenderOffset()
	switch {
	case server.Speed == 0 && !knownArrival:
		f.recordCorrection(errorDistance, errorDistance, CorrectionIdleSnap)
	case errorDistance >= SevereCorrectionDistance && !destinationReplaced && !knownArrival:
		f.recordCorrection(errorDistance, errorDistance, CorrectionSevereSnap)
	case errorDistance >= ModerateCorrectionDistance || destinationReplaced || (knownArrival && errorDistance > 0):
		f.renderOffset = movement.Point{X: errorX, Y: errorY}
		f.renderOffsetAt = now
		f.renderOffsetFor = max(RemoteCorrectionDuration, time.Duration(errorDistance/MaximumRemoteCorrectionSpeed*float64(time.Second)))
		f.recordCorrection(errorDistance, errorDistance, CorrectionGradual)
	default:
		// Small moving errors remain as a constant presentation offset until a
		// later correction or authoritative idle state, as required by ADR 0012.
		f.renderOffset = movement.Point{X: errorX, Y: errorY}
		f.renderOffsetAt = now
		f.recordCorrection(errorDistance, 0, CorrectionTolerated)
	}
}

func forwardPosition(previous, reconstructed movement.Point, authoritative movement.State) movement.Point {
	dx := authoritative.Destination.X - authoritative.Position.X
	dy := authoritative.Destination.Y - authoritative.Position.Y
	distance := math.Hypot(dx, dy)
	if distance == 0 {
		return reconstructed
	}
	ux, uy := dx/distance, dy/distance
	previousX, previousY := previous.X-authoritative.Position.X, previous.Y-authoritative.Position.Y
	previousProgress := previousX*ux + previousY*uy
	reconstructedProgress := (reconstructed.X-authoritative.Position.X)*ux + (reconstructed.Y-authoritative.Position.Y)*uy
	crossTrack := math.Abs(previousX*uy - previousY*ux)
	forwardLead := previousProgress - reconstructedProgress
	if crossTrack <= ModerateCorrectionDistance && forwardLead > 0 && forwardLead < SevereCorrectionDistance && previousProgress < distance {
		return previous
	}
	return reconstructed
}

func (f *Flight) Correct(authoritative movement.State, now time.Time) {
	local := f.State.At(now)
	server := authoritative.At(now)
	errorDistance := math.Hypot(local.Position.X-server.Position.X, local.Position.Y-server.Position.Y)
	f.clearRenderOffset()
	switch {
	case errorDistance >= SevereCorrectionDistance || server.Speed == 0:
		f.State = server
		kind := CorrectionSevereSnap
		if server.Speed == 0 {
			kind = CorrectionIdleSnap
		}
		f.recordCorrection(errorDistance, errorDistance, kind)
	case errorDistance >= ModerateCorrectionDistance:
		local.Position.X += (server.Position.X - local.Position.X) * .25
		local.Position.Y += (server.Position.Y - local.Position.Y) * .25
		local.Destination, local.Speed = server.Destination, server.Speed
		f.State = local
		f.recordCorrection(errorDistance, errorDistance*.25, CorrectionGradual)
	default:
		local.Destination, local.Speed = server.Destination, server.Speed
		f.State = local
		f.recordCorrection(errorDistance, 0, CorrectionTolerated)
	}
}

func (f *Flight) clearRenderOffset() {
	f.renderOffset = movement.Point{}
	f.renderOffsetAt = time.Time{}
	f.renderOffsetFor = 0
}

type DestinationInput struct {
	held            bool
	last            movement.Point
	lastSent        time.Time
	MinimumChange   float64
	MinimumInterval time.Duration
}

func NewDestinationInput() DestinationInput {
	return DestinationInput{MinimumChange: .4, MinimumInterval: 100 * time.Millisecond}
}

// Update captures ownership of an empty-world press until release. A gesture
// that starts on UI/entity never becomes world movement. A world-owned gesture
// ignores interactive regions crossed after the press until release.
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
