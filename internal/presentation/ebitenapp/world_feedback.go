package ebitenapp

import (
	"context"
	"image/color"
	"math"
	"strings"
	"time"

	"github.com/hajimehoshi/ebiten/v2"

	gameclient "github.com/ignoxx/spaceminer/internal/client"
	"github.com/ignoxx/spaceminer/internal/movement"
	"github.com/ignoxx/spaceminer/internal/presentation"
	spaceminerpb "github.com/ignoxx/spaceminer/proto/spaceminer/v1"
)

var worldPopupAmber = galleryTheme.Warning

var worldPopupRed = galleryTheme.Danger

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

// drawWorldPopups renders loot popups first and status popups on top. Their
// separate lanes prevent simultaneous rewards and warnings from colliding.
// Both lanes are clamped to the viewport so edge targets cannot bleed text.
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
		role := galleryCaption
		riseAmount := float32(44)
		anchorX, anchorY := float32(140), float32(-58)
		if kind == worldPopupStatus {
			lifetime = worldPopupStatusLifetime.Seconds()
			role = galleryLabel
			riseAmount = 26
			anchorX, anchorY = -190, -16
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
			textScale := responsiveTextScale(g.settings.TextScale, float32(g.width), 900)
			value := galleryFitText(pop.text, 280, role, textScale)
			bounds := rectangle{
				x:      min(max(8, at.X+anchorX+drift-140), float32(g.width)-288),
				y:      min(max(8, at.Y+anchorY-rise+fall), float32(g.height)-36),
				width:  280,
				height: 28,
			}
			galleryTextCentered(screen, value, bounds, role, textScale, clr)
		}
	}
}

// targetUnlockDistance is how far the ship may fly from its selected asteroid
// before the target is released. Beyond it the asteroid is off the radar and
// the chevrons would point at empty space, so the client asks the server to
// unlock the target.
const targetUnlockDistance = 1000.0

// updateTargetUnlock keeps the existing target-cleanup behavior without the
// superseded chevron HUD. Range guidance now lives in the shared target marker.
func (g *game) updateTargetUnlock(now time.Time) {
	if g.mining != nil && g.mining.TargetAsteroidId != "" {
		if asteroid, ok := g.asteroids[g.mining.TargetAsteroidId]; ok && asteroid.state != nil && !asteroidIsDepleted(asteroid.state) {
			ship := movement.Point{}
			if flight := g.flights[g.session.Initial.World.PlayerShipID]; flight != nil {
				ship = flight.PresentedAt(now).Position
			}
			position := gameclient.PredictedAsteroidPosition(asteroid.state, asteroid.receivedAt, now)
			if math.Hypot(position.X-ship.X, position.Y-ship.Y) > targetUnlockDistance {
				g.unlockMiningTarget(now)
			}
		}
	}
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
