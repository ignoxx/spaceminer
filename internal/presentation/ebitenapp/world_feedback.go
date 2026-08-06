package ebitenapp

import (
	"context"
	"fmt"
	"image/color"
	"math"
	"strings"
	"time"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/vector"

	gameclient "github.com/ignoxx/spaceminer/internal/client"
	"github.com/ignoxx/spaceminer/internal/movement"
	"github.com/ignoxx/spaceminer/internal/presentation"
	spaceminerpb "github.com/ignoxx/spaceminer/proto/spaceminer/v1"
)

var worldPopupAmber = color.RGBA{R: 255, G: 183, B: 77, A: 255}

var worldPopupRed = color.RGBA{R: 255, G: 76, B: 67, A: 255}

// miningStatusPopupFor maps the authoritative mining-rejection reason to a
// short status popup so the player always sees the real cause (cargo full,
// out of range, depleted, recharging) instead of a generic block.
func miningStatusPopupFor(reason string) (string, color.RGBA) {
	switch reason {
	case "cargo is full":
		return "CARGO FULL", worldPopupRed
	case "asteroid is out of mining range":
		return "BLOCKED  ·  OUT OF RANGE", worldPopupAmber
	case "asteroid is depleted":
		return "DEPLETED", worldPopupAmber
	case "insufficient energy", "mining systems are recharging":
		return "RECHARGING", worldPopupAmber
	default:
		return "MINING UNAVAILABLE", worldPopupAmber
	}
}

// World mining feedback lives anchored to the asteroid, where the player's
// eyes already are during an expedition. Two streams keep the readout calm:
// loot/resource gains arc up and to the right from the lock, while status
// events (cargo full, blocked) arc up and to the left and are drawn on top,
// so the two never overwrite or hide each other. Out of mining range, a small
// pulsing chevron stack points from the ship at the target instead of a bulky
// ring. None of it is authoritative; it is presentation derived from
// replicated state.

const (
	// worldPopupLifetime is how long a loot popup stays visible after it
	// spawns; loot popups are never overwritten, each gain gets its own popup
	// that finishes its animation, capped so a fast miner cannot accumulate
	// forever. Status popups (cargo full, blocked) live longer, move slower,
	// render larger, and are drawn above loot popups so they cannot be missed.
	worldPopupLifetime       = 1500 * time.Millisecond
	worldPopupStatusLifetime = 2300 * time.Millisecond
	worldPopupMaxLoot        = 4
	worldPopupScale          = 0.78
	worldPopupStatusScale    = 0.98
	worldPopupFade           = 0.45
)

type worldPopupKind int

const (
	worldPopupLoot worldPopupKind = iota
	worldPopupStatus
)

type worldPopup struct {
	asteroidID string
	kind       worldPopupKind
	text       string
	clr        color.RGBA
	born       time.Time
	seed       float64
}

func newPopupSeed() float64 {
	return float64(time.Now().Nanosecond()%628) / 100
}

// pushLootPopup spawns a fresh popup for each loot gain; it is not rewritten
// when the next gain arrives, so every popup completes its animation.
func (g *game) pushLootPopup(update *spaceminerpb.LootUpdate, now time.Time) {
	text := strings.TrimPrefix(lootFeedbackText(update), "LOOT  ")
	if text == "" || g.mining == nil {
		return
	}
	g.worldPopups = append(g.worldPopups, worldPopup{
		asteroidID: g.mining.TargetAsteroidId, kind: worldPopupLoot, text: text,
		clr: worldPopupAmber, born: now, seed: newPopupSeed(),
	})
	lootSeen := 0
	kept := g.worldPopups[:0]
	for _, pop := range g.worldPopups {
		if pop.kind == worldPopupLoot {
			lootSeen++
			if lootSeen > worldPopupMaxLoot {
				continue
			}
		}
		kept = append(kept, pop)
	}
	g.worldPopups = kept
}

// pushStatusPopup shows a single status event (cargo full, blocked) at the
// target; a new status replaces the previous one instead of stacking.
func (g *game) pushStatusPopup(asteroidID, text string, clr color.RGBA, now time.Time) {
	if asteroidID == "" {
		return
	}
	for i := range g.worldPopups {
		pop := &g.worldPopups[i]
		if pop.asteroidID == asteroidID && pop.kind == worldPopupStatus {
			pop.text, pop.clr, pop.born = text, clr, now
			return
		}
	}
	g.worldPopups = append(g.worldPopups, worldPopup{
		asteroidID: asteroidID, kind: worldPopupStatus, text: text,
		clr: clr, born: now, seed: newPopupSeed(),
	})
}

// pruneWorldPopups drops expired popups. Called from Update so dead popups do
// not accumulate during a long session.
func (g *game) pruneWorldPopups(now time.Time) {
	cutoff := now.Add(-worldPopupStatusLifetime)
	kept := g.worldPopups[:0]
	for _, pop := range g.worldPopups {
		if pop.born.After(cutoff) {
			kept = append(kept, pop)
		}
	}
	g.worldPopups = kept
}

// drawWorldPopups renders loot popups first and status popups on top. Loot
// drifts right and moves briskly; status drifts left, moves slowly, lives
// longer, and is drawn larger so it always out-ranks loot in attention.
func (g *game) drawWorldPopups(screen *ebiten.Image, camera presentation.Camera, now time.Time) {
	if !g.miningFeedback {
		return
	}
	for pass := 0; pass < 2; pass++ {
		kind := worldPopupLoot
		if pass == 1 {
			kind = worldPopupStatus
		}
		lifetime := worldPopupLifetime.Seconds()
		scale := worldPopupScale
		riseAmount := float32(44)
		if kind == worldPopupStatus {
			lifetime = worldPopupStatusLifetime.Seconds()
			scale = worldPopupStatusScale
			riseAmount = 26
		}
		for i := range g.worldPopups {
			pop := &g.worldPopups[i]
			if pop.kind != kind {
				continue
			}
			age := now.Sub(pop.born).Seconds()
			if age < 0 || age >= lifetime {
				continue
			}
			asteroid, ok := g.asteroids[pop.asteroidID]
			if !ok || asteroid.state == nil {
				continue
			}
			position := gameclient.PredictedAsteroidPosition(asteroid.state, asteroid.receivedAt, now)
			at := camera.WorldToScreen(position)
			if !visibleInViewport(at, 220, g.width, g.height) {
				continue
			}
			u := float32(age / lifetime)
			smooth := func(v float32) float32 { return v * v * (3 - 2*v) }
			// Fade in quickly at spawn and fade out over the tail so nothing
			// pops in or out; every popup feels like a short, pleasant motion.
			fadeIn := smooth(min(float32(1), u/0.25))
			fadeOut := smooth(max(float32(0), (u-worldPopupFade)/(1-worldPopupFade)))
			rise := riseAmount * smooth(u)
			fall := 14 * fadeOut
			if pop.kind == worldPopupLoot {
				fall = 28 * fadeOut
			}
			side := float32(1)
			if pop.kind == worldPopupStatus {
				side = -1
			}
			drift := side*(30*smooth(u)) + float32(math.Sin(age*2.6+pop.seed))*4*u
			clr := pop.clr
			clr.A = uint8(float32(clr.A) * fadeIn * (1 - fadeOut))
			textScale := scale * responsiveTextScale(g.settings.TextScale, float32(g.width), 900)
			drawTextCentered(screen, elide(pop.text, 34), float64(at.X+drift), float64(at.Y-rise+fall), textScale, clr)
		}
	}
}

// targetLockColor maps the locked asteroid's remaining HP to a colour so the
// lock itself communicates the rock's state: cyan while healthy, amber once
// worn, red when nearly depleted. Depleted rocks keep the amber bracket so a
// drained node never looks targetable.
func targetLockColor(state *spaceminerpb.AsteroidState, p uiPalette) color.RGBA {
	if state == nil || state.MaxHp == 0 {
		return p.amber
	}
	fraction := float64(state.RemainingHp) / float64(state.MaxHp)
	switch {
	case fraction > 0.5:
		return p.cyan
	case fraction > 0.2:
		return p.amber
	default:
		return color.RGBA{R: 255, G: 76, B: 67, A: 255}
	}
}

// targetUnlockDistance is how far the ship may fly from its selected asteroid
// before the target is released. Beyond it the asteroid is off the radar and
// the chevrons would point at empty space, so the client asks the server to
// unlock the target.
const targetUnlockDistance = 1000.0

// drawTargetRangeIndicator shows the out-of-range cue for the current target.
// It deliberately draws nothing in range and nothing for a depleted rock: only
// a pulsing chevron stack near the ship pointing at the target, plus an
// approach distance. The chevrons ripple outward so the motion is unmistakable,
// and the envelope drives a clear fade in and out instead of popping.
func (g *game) drawTargetRangeIndicator(screen *ebiten.Image, camera presentation.Camera, now time.Time) {
	if !g.miningFeedback {
		return
	}
	env := g.rangeCueEnvelope
	if env < 0.02 || (g.rangeCueDirX == 0 && g.rangeCueDirY == 0) {
		return
	}
	ship := movement.Point{}
	if flight := g.flights[g.session.Initial.World.PlayerShipID]; flight != nil {
		ship = flight.PresentedAt(now).Position
	}
	shipAt := camera.WorldToScreen(ship)
	dirX, dirY := g.rangeCueDirX, g.rangeCueDirY
	// Refresh the direction while the target is still mineable so the chevrons
	// track the rock; the stored direction carries the fade-out.
	if g.mining != nil && g.mining.TargetAsteroidId != "" {
		if asteroid, ok := g.asteroids[g.mining.TargetAsteroidId]; ok && asteroid.state != nil && !asteroidIsDepleted(asteroid.state) {
			position := gameclient.PredictedAsteroidPosition(asteroid.state, asteroid.receivedAt, now)
			dx, dy := position.X-ship.X, position.Y-ship.Y
			if d := math.Hypot(dx, dy); d > 0 {
				dirX, dirY = float32(dx)/float32(d), float32(dy)/float32(d)
			}
		}
	}
	angle := math.Atan2(float64(dirY), float64(dirX))
	baseX := shipAt.X + dirX*72
	baseY := shipAt.Y + dirY*72
	// The envelope drives both size and alpha so the chevrons visibly grow in
	// and shrink out instead of fading imperceptibly.
	scale := float32(worldPopupScale) * float32(responsiveTextScale(g.settings.TextScale, float32(g.width), 900)) * float32(0.5+0.5*env)
	for i := 0; i < 3; i++ {
		at := presentation.Point{X: baseX + dirX*float32(i)*17, Y: baseY + dirY*float32(i)*17}
		// Each chevron ripples with its own phase so the stack visibly marches
		// toward the target instead of sitting still.
		ripple := 0.5 + 0.5*math.Sin(g.effectTime*7-float64(i)*1.3)
		alpha := float32(env) * float32(.3+.7*ripple)
		size := (7 + float32(i)*1.5) * scale * float32(1+.22*ripple)
		drawChevron(screen, at, float32(angle), size, worldPopupAmber, alpha)
	}
	label := fmt.Sprintf("APPROACH  %.0f GU", g.rangeCueDistance)
	labelScale := worldPopupScale * responsiveTextScale(g.settings.TextScale, float32(g.width), 900)
	labelColor := worldPopupAmber
	labelColor.A = uint8(255 * env)
	drawTextCentered(screen, label, float64(shipAt.X), float64(shipAt.Y+60), labelScale, labelColor)
}

// updateRangeCue drives the chevron fade envelope from purely local state, so
// the cue never depends on a server round trip. The chevrons are visible only
// while the target is selected, not depleted, and farther than mining range but
// still within targetUnlockDistance. Crossing the unlock distance fades the
// cue out immediately and asks the server to release the target as cleanup.
func (g *game) updateRangeCue(now time.Time) {
	visible := 0.0
	if g.mining != nil && g.mining.TargetAsteroidId != "" {
		if asteroid, ok := g.asteroids[g.mining.TargetAsteroidId]; ok && asteroid.state != nil && !asteroidIsDepleted(asteroid.state) {
			ship := movement.Point{}
			if flight := g.flights[g.session.Initial.World.PlayerShipID]; flight != nil {
				ship = flight.PresentedAt(now).Position
			}
			position := gameclient.PredictedAsteroidPosition(asteroid.state, asteroid.receivedAt, now)
			dx, dy := position.X-ship.X, position.Y-ship.Y
			distance := math.Hypot(dx, dy)
			g.rangeCueDistance = distance
			if distance > 0 {
				g.rangeCueDirX, g.rangeCueDirY = float32(dx)/float32(distance), float32(dy)/float32(distance)
			}
			switch {
			case distance > targetUnlockDistance:
				// Too far: fade out locally now; the server unlock follows.
				g.unlockMiningTarget(now)
			case distance > g.localMiningRange():
				visible = 1
			}
		}
	}
	g.rangeCueEnvelope = float64(approachRate(float32(g.rangeCueEnvelope), float32(visible), now, &g.lastRangeCueUpdate, 2))
}

// unlockMiningTarget asks the server to release the selected asteroid once the
// ship is too far away. Rate-limited so only one request is sent per crossing.
func (g *game) unlockMiningTarget(now time.Time) {
	if !g.lastUnlockRequest.IsZero() && now.Sub(g.lastUnlockRequest) < time.Second {
		return
	}
	g.lastUnlockRequest = now
	if g.mining != nil && g.mining.TargetAsteroidId != "" && g.sendUnlockTarget != nil {
		_ = g.sendUnlockTarget(context.Background(), "")
	}
}

// drawChevron draws an open arrowhead (a chevron without a stem) pointing in
// the given direction.
func drawChevron(screen *ebiten.Image, at presentation.Point, angle float32, size float32, clr color.RGBA, alpha float32) {
	dirX, dirY := float32(math.Cos(float64(angle))), float32(math.Sin(float64(angle)))
	px, py := -dirY, dirX
	arm := size * .55
	base1 := presentation.Point{X: at.X - dirX*size + px*arm, Y: at.Y - dirY*size + py*arm}
	base2 := presentation.Point{X: at.X - dirX*size - px*arm, Y: at.Y - dirY*size - py*arm}
	stroke := clr
	stroke.A = uint8(float32(clr.A) * alpha)
	width := float32(2.4)
	vector.StrokeLine(screen, base1.X, base1.Y, at.X, at.Y, width, stroke, true)
	vector.StrokeLine(screen, base2.X, base2.Y, at.X, at.Y, width, stroke, true)
}
