package ebitenapp

import (
	"math"
	"time"

	"github.com/ignoxx/spaceminer/internal/movement"
	"github.com/ignoxx/spaceminer/internal/session"
)

const (
	biomeIntroRise     = 350 * time.Millisecond
	biomeIntroHold     = 3 * time.Second
	biomeIntroFade     = 850 * time.Millisecond
	biomeIntroCooldown = 12 * time.Second
)

type biomeIntroState struct {
	ID        string
	StartedAt time.Time
}

func (s biomeIntroState) alpha(now time.Time) float32 {
	if s.ID == "" || now.Before(s.StartedAt) {
		return 0
	}
	elapsed := now.Sub(s.StartedAt)
	switch {
	case elapsed < biomeIntroRise:
		return smoothUnit(float32(elapsed) / float32(biomeIntroRise))
	case elapsed < biomeIntroRise+biomeIntroHold:
		return 1
	case elapsed < biomeIntroRise+biomeIntroHold+biomeIntroFade:
		t := float32(elapsed-(biomeIntroRise+biomeIntroHold)) / float32(biomeIntroFade)
		return 1 - smoothUnit(t)
	default:
		return 0
	}
}

func smoothUnit(value float32) float32 {
	value = min(1, max(0, value))
	return value * value * (3 - 2*value)
}

type hullCrisisState struct {
	Stage       int
	FailedAt    time.Time
	FailureSeen bool
}

func hullWarningStage(hull, maximum float64) int {
	if maximum <= 0 {
		return 0
	}
	ratio := hull / maximum
	switch {
	case ratio <= 0:
		return 4
	case ratio <= .08:
		return 3
	case ratio <= .20:
		return 2
	case ratio <= .40:
		return 1
	default:
		return 0
	}
}

func (s hullCrisisState) failureAlpha(now time.Time) float32 {
	if s.FailedAt.IsZero() {
		return 0
	}
	elapsed := now.Sub(s.FailedAt)
	if elapsed < 0 || elapsed >= 4*time.Second {
		return 0
	}
	if elapsed < 300*time.Millisecond {
		return smoothUnit(float32(elapsed) / float32(300*time.Millisecond))
	}
	return 1 - smoothUnit(float32(elapsed-300*time.Millisecond)/float32(3700*time.Millisecond))
}

type backgroundMotionState struct {
	flow       float32
	lastUpdate time.Time
}

func (g *game) updateWorldPresentation(now time.Time) {
	flight := g.flights[g.playerShipID]
	if flight == nil {
		return
	}
	state := flight.PresentedAt(now)
	biome := biomeAt(state.Position, g.content.world, g.content.biomes)
	g.observeBiome(biome.ID, now)
	g.worldTransition = g.backgroundTransitionFor(state.Position, movementVelocity(state), now)
}

func movementVelocity(state movement.State) movement.Point {
	dx := state.Destination.X - state.Position.X
	dy := state.Destination.Y - state.Position.Y
	distance := math.Hypot(dx, dy)
	if distance <= .001 || state.Speed <= 0 {
		return movement.Point{}
	}
	return movement.Point{X: dx / distance * state.Speed, Y: dy / distance * state.Speed}
}

func (g *game) observeBiome(id string, now time.Time) {
	if id == "" || id == g.currentBiomeID {
		return
	}
	if g.currentBiomeID == "" {
		g.currentBiomeID = id
		return
	}
	g.currentBiomeID = id
	if g.lastBiomeIntros == nil {
		g.lastBiomeIntros = make(map[string]time.Time)
	}
	if shown := g.lastBiomeIntros[id]; !shown.IsZero() && now.Sub(shown) < biomeIntroCooldown {
		return
	}
	g.lastBiomeIntros[id] = now
	g.biomeIntro = biomeIntroState{ID: id, StartedAt: now}
}

func (g *game) backgroundTransitionFor(position, velocity movement.Point, now time.Time) backgroundTransition {
	base := backgroundTransitionAt(position, velocity, g.content.world, g.content.biomes)
	dx := position.X - g.content.world.StationX
	dy := position.Y - g.content.world.StationY
	radius := math.Hypot(dx, dy)
	if radius < 1 || base.ftlIntensity <= 0 {
		g.backgroundMotion.flow = approachRate(g.backgroundMotion.flow, 0, now, &g.backgroundMotion.lastUpdate, 2.2)
		return base
	}
	radialX, radialY := dx/radius, dy/radius
	radialSpeed := velocity.X*radialX + velocity.Y*radialY
	totalSpeed := math.Hypot(velocity.X, velocity.Y)
	stopped := totalSpeed <= .01
	alignment := 1.0
	if !stopped {
		alignment = math.Abs(radialSpeed) / totalSpeed
	}
	// Tangential corridor travel is not an FTL crossing. Fade the travel
	// tunnel back into the currently authoritative biome instead of rotating
	// streaks with every cursor change. An idle ship is different: it remains
	// suspended in the dark seam while the streaks coast to a stop.
	crossing := smoothUnit(float32((alignment - .28) / .52))
	speedWeight := smoothUnit(float32((math.Abs(radialSpeed) - 18) / 105))
	desiredFlow := float32(0)
	if radialSpeed > 0 {
		desiredFlow = crossing * speedWeight
	} else if radialSpeed < 0 {
		desiredFlow = -crossing * speedWeight
	}
	g.backgroundMotion.flow = approachRate(g.backgroundMotion.flow, desiredFlow, now, &g.backgroundMotion.lastUpdate, 2.2)
	// The old full-strength tunnel dominated the calm travel rhythm. Keep its
	// contrast below the surrounding biome while retaining a readable sense
	// of acceleration.
	base.ftlIntensity *= float32(math.Abs(float64(g.backgroundMotion.flow))) * .58
	if !stopped {
		base.environmentAlpha = 1 - (1-base.environmentAlpha)*crossing
	}
	base.travelDirection = [2]float32{float32(radialX), float32(radialY)}
	base.flow = g.backgroundMotion.flow
	return base
}

func approach(current, target float32, now time.Time, previous *time.Time) float32 {
	return approachRate(current, target, now, previous, 3.2)
}

func approachRate(current, target float32, now time.Time, previous *time.Time, rate float64) float32 {
	if previous.IsZero() {
		*previous = now
		return target
	}
	dt := min(now.Sub(*previous).Seconds(), .1)
	*previous = now
	weight := float32(1 - math.Exp(-dt*rate))
	return current + (target-current)*weight
}

func chatWindow(total, capacity, offset int) (start, end, clamped int) {
	if capacity <= 0 || total <= 0 {
		return 0, 0, 0
	}
	capacity = min(capacity, total)
	clamped = min(max(0, offset), total-capacity)
	end = total - clamped
	start = max(0, end-capacity)
	return
}

func biomeByID(id string, biomes []session.BiomeDefinition) (session.BiomeDefinition, bool) {
	for _, biome := range biomes {
		if biome.ID == id {
			return biome, true
		}
	}
	return session.BiomeDefinition{}, false
}
