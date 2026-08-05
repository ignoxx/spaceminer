package ebitenapp

import (
	"image"
	"image/color"
	"math"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/ignoxx/spaceminer/internal/presentation"
	spaceminerpb "github.com/ignoxx/spaceminer/proto/spaceminer/v1"
)

// world lighting is intentionally local and additive. It gives the world the
// soft material glow from the visual direction without introducing a full
// screen bloom pass that would flatten silhouettes and HUD contrast.

var softDotImage *ebiten.Image

func newSoftDotSource() *image.RGBA {
	const n = 64
	img := image.NewRGBA(image.Rect(0, 0, n, n))
	for y := 0; y < n; y++ {
		for x := 0; x < n; x++ {
			d := math.Hypot(float64(x-n/2)+0.5, float64(y-n/2)+0.5) / (n / 2)
			// Reach zero well before the texture border. Linear filtering can
			// no longer expose a faint square around large auras.
			a := math.Max(0, math.Min(1, (0.91-d)/0.91))
			a = a * a * (3 - 2*a)
			img.SetRGBA(x, y, color.RGBA{R: 255, G: 255, B: 255, A: uint8(255 * a * a)})
		}
	}
	return img
}

// softDot is shared by mining contact bloom and world material lighting.
func softDot() *ebiten.Image {
	if softDotImage == nil {
		softDotImage = ebiten.NewImageFromImage(newSoftDotSource())
	}
	return softDotImage
}

// drawGlow stamps one additive soft dot. Alpha is deliberately supplied by
// the caller so different visual states can share the same artifact-free
// radial source.
func drawGlow(dst *ebiten.Image, x, y, diameter float32, r, g, b, alpha float32) {
	if alpha <= 0.003 || diameter <= 0 {
		return
	}
	op := &ebiten.DrawImageOptions{Blend: ebiten.BlendLighter, Filter: ebiten.FilterLinear}
	op.ColorScale.Scale(alpha*r, alpha*g, alpha*b, alpha)
	op.GeoM.Scale(float64(diameter)/64, float64(diameter)/64)
	op.GeoM.Translate(float64(x-diameter/2), float64(y-diameter/2))
	dst.DrawImage(softDot(), op)
}

func asteroidGlowColor(familyID, biomeID string) (float32, float32, float32) {
	palette := asteroidPaletteFor(familyID, biomeID)
	return clampGlowColor(palette.accent[0]*.72 + palette.rim[0]*.28),
		clampGlowColor(palette.accent[1]*.72 + palette.rim[1]*.28),
		clampGlowColor(palette.accent[2]*.72 + palette.rim[2]*.28)
}

func clampGlowColor(value float32) float32 {
	return max(0, min(1, value))
}

func (g *game) drawAsteroidWorldGlow(screen *ebiten.Image, at presentation.Point, size float32, state *spaceminerpb.AsteroidState, elapsed float64, selected, mining, reduced bool) {
	if reduced || state == nil || asteroidIsDepleted(state) {
		return
	}
	intensity := float32(.30)
	diameter := size * 1.48
	if selected {
		intensity = .72
		diameter = size * 1.66
	}
	if mining {
		intensity = 1.02
		diameter = size * 1.82
	}
	pulse := float32(.94 + .06*math.Sin(elapsed*.64+float64(stableVisualHash(state.GetAsteroidId())%6283)/1000))
	// The shader's spread is source-space, so keep the old size-dependent
	// intent as a small intensity compensation for large silhouettes.
	intensity *= pulse * min(1.18, max(.82, diameter/120))
	g.drawAsteroidGlowAsset(screen, at, size, g.content.asteroidVisuals[state.GetFamilyId()], state.GetFamilyId(), state.GetBiomeId(), stableVisualHash(state.GetAsteroidId()), intensity)
}

func (g *game) drawAsteroidWorldGlowPass(screen *ebiten.Image, entries []asteroidRenderEntry) {
	for _, entry := range entries {
		state := entry.view.state
		if state == nil {
			continue
		}
		at := entry.screenPosition
		size := entry.size
		if !visibleInViewport(at, size*1.8, g.width, g.height) {
			continue
		}
		selected := g.mining != nil && g.mining.TargetAsteroidId == state.AsteroidId
		mining := false
		if key, ok := g.miningByAsteroid[state.AsteroidId]; ok {
			if fx := g.miningFXs[key]; fx != nil {
				mining = fx.mining
				if mining && !g.settings.ReducedEffects {
					shakeX, shakeY := fx.shakeOffset(g.effectTime, g.miningStages[state.AsteroidId])
					at.X += shakeX
					at.Y += shakeY
				}
			}
		}
		g.drawAsteroidWorldGlow(screen, at, size, state, g.effectTime, selected, mining, g.settings.ReducedEffects)
	}
}
