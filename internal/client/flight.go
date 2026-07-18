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
)

type Flight struct {
	diagnostics       flightDiagnostics
	lastAuthoritative time.Time
	localTimeAnchor   time.Time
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
}

// ApplyAuthoritative accepts only movement states newer than the last server
// state seen for this ship. A remote ship beginning travel is reconstructed
// from the authoritative start and timestamp, while retaining any forward
// progress already rendered since the preceding idle state.
func (f *Flight) ApplyAuthoritative(authoritative movement.State, receivedAt time.Time) bool {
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
	f.lastAuthoritative = authoritative.UpdatedAt
	authoritative.UpdatedAt = f.localTimeAnchor.Add(authoritative.UpdatedAt.Sub(f.serverTimeAnchor))
	if previous.Speed <= 0 && authoritative.Speed > 0 {
		reconstructed := authoritative.At(receivedAt)
		reconstructed.Position = forwardPosition(previous.Position, reconstructed.Position, authoritative)
		reconstructed.UpdatedAt = receivedAt
		f.State = reconstructed
		return true
	}
	f.Correct(authoritative, receivedAt)
	return true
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
// pauses while crossing interactive regions and resumes only in open world.
func (i *DestinationInput) Update(pressed, down bool, world movement.Point, overInteractive bool, now time.Time) (movement.Point, bool) {
	if pressed && !overInteractive {
		i.held = true
		i.last, i.lastSent = world, now
		return world, true
	}
	if !down {
		i.held = false
		return movement.Point{}, false
	}
	if overInteractive {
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
