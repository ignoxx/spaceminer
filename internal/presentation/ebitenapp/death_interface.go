package ebitenapp

import (
	"fmt"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/vector"
	"github.com/ignoxx/spaceminer/internal/presentation"
)

func deathNoticeOpenHangarRect(r rectangle) rectangle {
	u := min(r.width/1120, r.height/780)
	return rectangle{x: r.x + r.width - 312*u, y: r.y + r.height - 86*u, width: 270 * u, height: 46 * u}
}

func (g *game) drawDeathNotice(screen *ebiten.Image, r rectangle, p uiPalette) {
	drawReferenceCanvas(screen, r, rectangle{width: r.width, height: r.height}, &g.stationSurface, func(surface *ebiten.Image, reference rectangle) {
		u := min(reference.width/1120, reference.height/780)
		s := g.settings.TextScale * float64(u)
		fillPanel(surface, reference, stationWorkspaceFill(p.panel), p.amber)
		drawText(surface, "SHIP LOST", float64(reference.x+34*u), float64(reference.y+40*u), 1.65*s, p.amber)
		drawText(surface, "EMERGENCY RECOVERY WINDOW", float64(reference.x+34*u), float64(reference.y+78*u), .95*s, p.cyan)
		notice := g.deathNotice
		if notice == nil {
			drawText(surface, "Recovery state unavailable.", float64(reference.x+34*u), float64(reference.y+150*u), 1.05*s, p.muted)
			return
		}
		lostShip, _ := g.ship(notice.ShipId)
		lostShipLabel := lostShip.Name
		if lostShipLabel == "Unknown ship" {
			lostShipLabel = notice.ShipId
		}
		previewX := reference.x + reference.width - 190*u
		previewY := reference.y + 232*u
		vector.StrokeRect(surface, previewX-112*u, previewY-112*u, 224*u, 224*u, max(1, u), p.cyanSoft, false)
		drawTextCentered(surface, "LOST HULL", float64(previewX), float64(previewY-132*u), .72*s, p.muted)
		g.drawShipPresentationIcon(surface, presentation.Point{X: previewX, Y: previewY}, 184*u, lostShip, p.amber, p)
		drawTextCentered(surface, elide(lostShipLabel, 22), float64(previewX), float64(previewY+124*u), .78*s, p.text)
		status := "SHIP NOT RECOVERED"
		statusColor := p.amber
		if notice.Recovered {
			status = "INSURANCE RECOVERED THIS SHIP"
			statusColor = p.cyan
		}
		drawText(surface, status, float64(reference.x+34*u), float64(reference.y+144*u), 1.15*s, statusColor)
		drawText(surface, fmt.Sprintf("Destroyed ship  %s", lostShipLabel), float64(reference.x+34*u), float64(reference.y+190*u), 1.0*s, p.text)
		drawText(surface, fmt.Sprintf("Ship record  %d expeditions  ·  %.0f gu  ·  %d CU", notice.ShipExpeditions, notice.ShipDistance, notice.ShipCargoUnits), float64(reference.x+34*u), float64(reference.y+214*u), .9*s, p.muted)
		drawText(surface, fmt.Sprintf("Recovery hull %.0f   ·   energy %.0f", notice.RecoveryHull, notice.RecoveryEnergy), float64(reference.x+34*u), float64(reference.y+250*u), 1.0*s, p.text)
		cargo := "Cargo manifest lost"
		if !notice.CargoLost {
			cargo = "Cargo manifest retained"
		}
		drawText(surface, cargo, float64(reference.x+34*u), float64(reference.y+286*u), 1.0*s, p.muted)
		if notice.ReplacementShipId != "" && notice.ReplacementShipId != notice.ShipId {
			drawText(surface, "Fallback ship  "+notice.ReplacementShipId, float64(reference.x+34*u), float64(reference.y+322*u), 1.0*s, p.text)
		}
		drawText(surface, "Your ship is back at the station. Review the hangar before departing again.", float64(reference.x+34*u), float64(reference.y+380*u), .95*s, p.muted)
		button(surface, deathNoticeOpenHangarRect(reference), "OPEN HANGAR", true, p, s)
		drawText(surface, "CLICK OPEN HANGAR  ·  ENTER / ESC ALSO RETURN", float64(reference.x+34*u), float64(reference.y+reference.height-20*u), .72*s, p.muted)
	})
}

func (g *game) handleDeathNoticeClick(x, y float32, layout interfaceLayout) error {
	// Recovery has one safe destination and no destructive secondary actions.
	// Let any pointer edge accept the action; this keeps the visible button
	// usable across window scaling and makes an imprecise click behave like
	// the explicit OPEN HANGAR action. The coordinates remain in the seam so
	// a future multi-action recovery screen can narrow the target again.
	_ = x
	_ = y
	_ = layout
	g.dismissDeathNotice()
	return nil
}

func (g *game) dismissDeathNotice() {
	g.deathNoticeOpen = false
	g.openStationWorkspace()
	g.stationTab = 1
}
