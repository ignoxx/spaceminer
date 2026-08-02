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

func hullCrisisPanelRect(width, height int) rectangle {
	panelWidth := min(float32(520), max(float32(300), float32(width)-32))
	panelHeight := float32(82)
	return rectangle{
		x:      (float32(width) - panelWidth) / 2,
		y:      max(float32(16), min(float32(28), float32(height)*.04)),
		width:  panelWidth,
		height: panelHeight,
	}
}

func hullCrisisCopy(stage int, radiation bool) (headline, detail string) {
	critical := stage >= 3
	if radiation {
		if critical {
			return "RADIATION CRITICAL", "Hull is draining · turn toward the SAFE BELT"
		}
		return "RADIATION WARNING", "Hull is taking damage · turn toward the SAFE BELT"
	}
	if critical {
		return "HULL CRITICAL", "Integrity is failing · return to the station"
	}
	return "HULL WARNING", "Integrity is falling · return to the station"
}

func (g *game) drawHullCrisis(screen *ebiten.Image, p uiPalette) {
	stage := g.hullCrisis.Stage
	if stage == 0 || g.hasFocusedUI() {
		return
	}
	alert := hullCrisisPanelRect(g.width, g.height)
	fill := p.panel
	fill.A = 242
	drawUIPanel(screen, alert, uiPanelStyle{Fill: fill, Stroke: p.amber, StrokeWidth: 2})
	radiation := g.mining != nil && g.mining.RadiationExposure > g.shipRadiationResistance()
	headline, detail := hullCrisisCopy(stage, radiation)
	scale := responsiveTextScale(g.settings.TextScale, alert.width, 520)
	drawText(screen, headline, float64(alert.x+16), float64(alert.y+13), .86*scale, p.amber)
	drawText(screen, detail, float64(alert.x+16), float64(alert.y+39), .64*scale, p.text)
	fraction := float32(0)
	if g.mining != nil && g.mining.MaxHull > 0 {
		fraction = hudFraction(g.mining.Hull, g.mining.MaxHull)
	}
	drawBar(screen, alert.x+16, alert.y+64, min(float32(170), alert.width*.38), 7, fraction, p.amber, p.cyanSoft)
	drawTextRight(screen, fmt.Sprintf("HULL %.0f%%", fraction*100), float64(alert.x+alert.width-16), float64(alert.y+58), .58*scale, p.muted)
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
