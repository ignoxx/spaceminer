package ebitenapp

import (
	"fmt"
	"image/color"
	"strings"
	"time"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/vector"
)

const HullCrisisShaderPath = "shaders/hull_crisis.kage"

func (g *game) drawHullCrisis(screen *ebiten.Image, p uiPalette, now time.Time) {
	stage := g.hullCrisis.Stage
	failureAlpha := g.hullCrisis.failureAlpha(now)
	if stage == 0 && failureAlpha <= 0 {
		return
	}
	shader := g.assets.shader(HullCrisisShaderPath)
	if shader != nil {
		elapsed := float32(g.effectTime)
		reduced := float32(0)
		if g.settings.ReducedEffects {
			elapsed = 0
			reduced = 1
		}
		severity := float32(stage)
		if failureAlpha > 0 {
			severity = 4
		}
		op := &ebiten.DrawRectShaderOptions{Uniforms: map[string]any{
			"Resolution":     []float32{float32(g.width), float32(g.height)},
			"Time":           elapsed,
			"Severity":       severity,
			"ReducedEffects": reduced,
		}}
		screen.DrawRectShader(g.width, g.height, shader, op)
	}
	if failureAlpha <= 0 {
		return
	}
	veil := color.RGBA{A: uint8(170 * failureAlpha)}
	vector.FillRect(screen, 0, 0, float32(g.width), float32(g.height), veil, false)
	red := color.RGBA{R: 255, G: 72, B: 46, A: uint8(255 * failureAlpha)}
	text := color.RGBA{R: 244, G: 234, B: 226, A: uint8(255 * failureAlpha)}
	cx, cy := float64(g.width)/2, float64(g.height)*.42
	drawTextCentered(screen, "HULL FAILURE", cx, cy, 2.7*g.settings.TextScale, text)
	drawTextCentered(screen, "EMERGENCY RECOVERY LINK ACTIVE", cx, cy+58, 1.0*g.settings.TextScale, red)
	vector.StrokeLine(screen, float32(cx)-210, float32(cy)+92, float32(cx)+210, float32(cy)+92, 2, red, true)
}

func (g *game) drawBiomeIntro(screen *ebiten.Image, p uiPalette, now time.Time) {
	alpha := g.biomeIntro.alpha(now)
	if alpha <= 0 {
		return
	}
	biome, ok := biomeByID(g.biomeIntro.ID, g.content.biomes)
	if !ok {
		return
	}
	families := make([]string, 0, len(biome.AsteroidFamilies))
	for _, weighted := range biome.AsteroidFamilies {
		name := g.content.asteroidFamilies[weighted.FamilyID]
		if name == "" {
			name = strings.ReplaceAll(weighted.FamilyID, "_", " ")
		}
		families = append(families, strings.ToUpper(name))
	}
	ink := color.RGBA{R: p.text.R, G: p.text.G, B: p.text.B, A: uint8(235 * alpha)}
	accent := color.RGBA{R: p.cyan.R, G: p.cyan.G, B: p.cyan.B, A: uint8(210 * alpha)}
	dim := color.RGBA{R: p.muted.R, G: p.muted.G, B: p.muted.B, A: uint8(205 * alpha)}
	cx := float64(g.width) / 2
	y := float64(g.height) * .22
	drawTextCentered(screen, strings.ToUpper(biome.Name), cx, y, 2.45*g.settings.TextScale, ink)
	vector.StrokeLine(screen, float32(cx)-250, float32(y)+56, float32(cx)+250, float32(y)+56, 2, accent, true)
	drawTextCentered(screen, strings.Join(families, "  /  "), cx, y+78, .96*g.settings.TextScale, accent)
	drawTextCentered(screen, fmt.Sprintf("RADIATION %.0f  ·  %s", biome.Radiation, strings.ToUpper(biome.ExplorationSignificance)), cx, y+108, .78*g.settings.TextScale, dim)
}
