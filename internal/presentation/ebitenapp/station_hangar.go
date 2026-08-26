package ebitenapp

import (
	"fmt"
	"sort"

	"github.com/hajimehoshi/ebiten/v2"
	gamecontent "github.com/ignoxx/spaceminer/internal/content"
	"github.com/ignoxx/spaceminer/internal/presentation"
	"github.com/ignoxx/spaceminer/internal/session"
)

const (
	stationHangarRowHeight = float32(92)
	stationHangarRowGap    = float32(8)
)

type stationHangarLayout struct {
	List, Rows, Detail rectangle
	Capacity           int
	RowStep            float32
}

func sortedHangarShips(ships []session.ShipDefinition) []session.ShipDefinition {
	result := append([]session.ShipDefinition(nil), ships...)
	sort.Slice(result, func(i, j int) bool { return result[i].Name < result[j].Name })
	return result
}

func stationHangarLayoutFor(area rectangle, count int, u float32) stationHangarLayout {
	listWidth := min(300*u, area.width*.36)
	list := rectangle{area.x, area.y, listWidth, area.height}
	rowStep := (stationHangarRowHeight + stationHangarRowGap) * u
	capacity := max(0, int((list.height+stationHangarRowGap*u)/rowStep))
	rows := list
	if count > capacity {
		rows.width -= 12 * u
	}
	return stationHangarLayout{
		List: list, Rows: rows,
		Detail:   rectangle{area.x + listWidth + 20*u, area.y, area.width - listWidth - 20*u, area.height},
		Capacity: capacity,
		RowStep:  rowStep,
	}
}

func stationHangarWindowStart(count, capacity, selected int) int {
	if count <= 0 || capacity <= 0 {
		return 0
	}
	selected = min(max(0, selected), count-1)
	return min(max(0, selected-capacity+1), max(0, count-capacity))
}

func (g *game) stationHangarWindow(count, capacity int) int {
	maximum := max(0, count-capacity)
	if !g.stationHangarScrollReady {
		g.stationHangarScrollStart = stationHangarWindowStart(count, capacity, g.stationShipIndex)
		g.stationHangarScrollReady = true
	}
	g.stationHangarScrollStart = min(max(0, g.stationHangarScrollStart), maximum)
	return g.stationHangarScrollStart
}

func (g *game) revealStationHangarSelection(count, capacity int) {
	start := g.stationHangarWindow(count, capacity)
	if g.stationShipIndex < start {
		g.stationHangarScrollStart = g.stationShipIndex
	} else if g.stationShipIndex >= start+capacity {
		g.stationHangarScrollStart = g.stationShipIndex - capacity + 1
	}
	g.stationHangarScrollStart = min(max(0, g.stationHangarScrollStart), max(0, count-capacity))
}

func stationHangarScrollState(count int, layout stationHangarLayout, start int) scrollState {
	state := scrollState{offset: float32(start) * layout.RowStep}
	state.Set(float32(count)*layout.RowStep, float32(layout.Capacity)*layout.RowStep)
	return state
}

func stationHangarScrollBarGeometry(count int, layout stationHangarLayout, start int) (track, thumb rectangle, ok bool) {
	state := stationHangarScrollState(count, layout, start)
	return uiScrollBarGeometry(layout.List, state, newUIScrollBarStyle(uiPalette{}))
}

func (g *game) beginStationHangarScrollDrag(count int, layout stationHangarLayout, x, y float32) bool {
	start := g.stationHangarWindow(count, layout.Capacity)
	track, thumb, ok := stationHangarScrollBarGeometry(count, layout, start)
	if !ok {
		return false
	}
	hit := rectangle{x: track.x - 9, y: track.y, width: track.width + 18, height: track.height}
	if !hit.contains(x, y) {
		return false
	}
	thumbHit := rectangle{x: hit.x, y: thumb.y - 3, width: hit.width, height: thumb.height + 6}
	g.stationHangarScrollGrabY = thumb.height / 2
	if thumbHit.contains(x, y) {
		g.stationHangarScrollGrabY = y - thumb.y
	}
	g.stationHangarScrollDrag = true
	g.updateStationHangarScrollDrag(count, layout, y)
	return true
}

func (g *game) updateStationHangarScrollDrag(count int, layout stationHangarLayout, y float32) {
	track, thumb, ok := stationHangarScrollBarGeometry(count, layout, g.stationHangarWindow(count, layout.Capacity))
	if !ok {
		return
	}
	travel := max(float32(1), track.height-thumb.height)
	progress := min(max(float32(0), (y-g.stationHangarScrollGrabY-track.y)/travel), float32(1))
	maximum := max(0, count-layout.Capacity)
	g.stationHangarScrollStart = min(max(0, int(progress*float32(maximum)+.5)), maximum)
}

func stationHangarPreviewRect(layout stationHangarLayout, u float32) (rectangle, bool) {
	y := layout.Rows.y + float32(layout.Capacity)*layout.RowStep
	height := layout.Rows.y + layout.Rows.height - y
	if height < 18*u {
		return rectangle{}, false
	}
	return rectangle{x: layout.Rows.x, y: y, width: layout.Rows.width, height: height}, true
}

func stationHangarRows(area rectangle, count int, u float32) []rectangle {
	rowHeight, gap := stationHangarRowHeight*u, stationHangarRowGap*u
	capacity := max(0, int((area.height+gap)/(rowHeight+gap)))
	count = min(count, capacity)
	rows := make([]rectangle, count)
	for i := range rows {
		rows[i] = rectangle{x: area.x, y: area.y + float32(i)*(rowHeight+gap), width: area.width, height: rowHeight}
	}
	return rows
}

func stationHangarActionRects(layout stationHangarLayout, u float32) (primary, insurance rectangle) {
	pad := 22 * u
	inner := rectangle{layout.Detail.x + pad, layout.Detail.y + pad, layout.Detail.width - 2*pad, layout.Detail.height - 2*pad}
	primaryWidth := min(250*u, inner.width*.56)
	primary = rectangle{inner.x + inner.width - primaryWidth, inner.y + inner.height - 48*u, primaryWidth, 48 * u}
	insuranceWidth := min(170*u, inner.width-primary.width-12*u)
	insurance = rectangle{primary.x - 12*u - insuranceWidth, primary.y, insuranceWidth, primary.height}
	return primary, insurance
}

func (g *game) moveStationShipCursor(delta int) bool {
	ships := sortedHangarShips(g.content.ships)
	if len(ships) == 0 {
		return false
	}
	next := min(max(0, g.stationShipIndex+delta), len(ships)-1)
	if next == g.stationShipIndex && g.stationShipCursorID == ships[next].ID {
		return false
	}
	g.stationShipIndex = next
	g.stationShipCursorID = ships[next].ID
	return true
}

func (g *game) drawConnectedGalleryHangar(screen *ebiten.Image, area rectangle, p uiPalette, u float32, textScale float64) {
	ships := sortedHangarShips(g.content.ships)
	if len(ships) == 0 {
		galleryText(screen, "No ship definitions are available.", area.x, area.y, galleryBody, textScale, galleryTheme.TextMuted)
		return
	}
	if g.stationShipCursorID == "" {
		g.syncStationShipIndex()
	}
	if g.stationShipIndex < 0 || g.stationShipIndex >= len(ships) {
		g.stationShipIndex = 0
	}
	layout := stationHangarLayoutFor(area, len(ships), u)
	start := g.stationHangarWindow(len(ships), layout.Capacity)
	visible := min(layout.Capacity, len(ships)-start)
	rows := stationHangarRows(layout.Rows, visible, u)
	for visibleIndex, r := range rows {
		index := start + visibleIndex
		ship := ships[index]
		owned := g.ownedShip(ship.ID)
		selected := index == g.stationShipIndex
		fill, border := galleryTheme.SurfaceInteractive, galleryTheme.BorderQuiet
		if selected {
			fill, border = galleryMix(fill, galleryTheme.AccentSoft, .48), galleryTheme.Accent
		}
		drawGallerySurface(screen, r, gallerySurfaceStyle{fill: fill, border: border, radius: 9})
		if ship.ID == g.station.SelectedShipId {
			drawAdaptivePill(screen, rectangle{r.x + 6*u, r.y + 12*u, 3, r.height - 24*u}, galleryTheme.Accent)
		}
		portrait := rectangle{r.x + 14*u, r.y + 10*u, r.height - 20*u, r.height - 20*u}
		drawGallerySurface(screen, portrait, galleryControlSurface(galleryTheme.CanvasRaised, galleryTheme.BorderQuiet))
		iconTone := galleryTheme.TextDisabled
		if owned != nil && owned.Usable {
			iconTone = galleryTheme.Highlight
		}
		g.drawShipPresentationIcon(screen, presentation.Point{X: portrait.x + portrait.width/2, Y: portrait.y + portrait.height/2}, portrait.width*.72, ship, iconTone, p)
		textX := portrait.x + portrait.width + 14*u
		nameTone := galleryTheme.TextMuted
		if owned != nil && owned.Usable {
			nameTone = galleryTheme.Text
		}
		textWidth := r.x + r.width - textX - 12*u
		galleryText(screen, galleryFitText(ship.Name, textWidth, galleryHeading, textScale), textX, r.y+16*u, galleryHeading, textScale, nameTone)
		role := ship.Role
		roleTone := galleryTheme.TextMuted
		if owned == nil || !owned.Usable {
			role = "LOCKED · " + role
			roleTone = galleryTheme.Warning
		}
		galleryText(screen, galleryFitText(role, textWidth, galleryCaption, textScale), textX, r.y+44*u, galleryCaption, textScale, roleTone)
		status := "INSURED"
		switch {
		case owned == nil:
			status = galleryNumber(ship.CreditCost) + " CR"
		case ship.ID == g.station.SelectedShipId:
			status = "CURRENT SHIP"
		case !owned.Insured && ship.InsuranceMode != "never":
			status = "NO ACTIVE INSURANCE"
		}
		galleryText(screen, galleryFitText(status, textWidth, galleryCaption, textScale), textX, r.y+66*u, galleryCaption, textScale, galleryTheme.TextMuted)
	}
	if next := start + visible; next < len(ships) {
		if preview, ok := stationHangarPreviewRect(layout, u); ok {
			ship := ships[next]
			fill, border := galleryTheme.SurfaceInteractive, galleryTheme.BorderQuiet
			fill.A, border.A = 116, 100
			drawGallerySurface(screen, preview, gallerySurfaceStyle{fill: fill, border: border, radius: 9})
			portraitSize := max(12*u, preview.height-12*u)
			portrait := rectangle{preview.x + 8*u, preview.y + 6*u, portraitSize, portraitSize}
			drawGallerySurface(screen, portrait, galleryControlSurface(galleryTheme.CanvasRaised, border))
			iconTone := galleryTheme.TextDisabled
			iconTone.A = 125
			g.drawShipPresentationIcon(screen, presentation.Point{X: portrait.x + portrait.width/2, Y: portrait.y + portrait.height/2}, portrait.width*.72, ship, iconTone, p)
			nameTone := galleryTheme.TextMuted
			nameTone.A = 138
			textX := portrait.x + portrait.width + 10*u
			galleryTextVCenter(screen, galleryFitText(ship.Name, preview.x+preview.width-textX-36*u, galleryCaption, textScale), rectangle{textX, preview.y, preview.width - (textX - preview.x) - 36*u, preview.height}, galleryCaption, textScale, nameTone)
			drawAdaptiveIcon(screen, rectangle{preview.x + preview.width - 27*u, preview.y + (preview.height-18*u)/2, 18 * u, 18 * u}, adaptiveIconChevronDown, nameTone)
		}
	}
	if len(ships) > layout.Capacity {
		state := stationHangarScrollState(len(ships), layout, start)
		drawUIScrollBar(screen, layout.List, state, newUIScrollBarStyle(p))
	}

	ship := ships[g.stationShipIndex]
	detail := layout.Detail
	drawGallerySurface(screen, detail, gallerySurfaceStyle{fill: galleryTheme.CanvasRaised, border: galleryTheme.BorderQuiet, radius: 12})
	pad := 22 * u
	inner := rectangle{detail.x + pad, detail.y + pad, detail.width - 2*pad, detail.height - 2*pad}
	portraitH := min(190*u, inner.height*.42)
	portrait := rectangle{inner.x, inner.y, min(300*u, inner.width*.42), portraitH}
	drawGallerySurface(screen, portrait, gallerySurfaceStyle{fill: galleryTheme.CanvasRaised, border: galleryTheme.BorderQuiet, radius: 12, edgeLight: true})
	g.drawShipPresentationIcon(screen, presentation.Point{X: portrait.x + portrait.width/2, Y: portrait.y + portrait.height/2}, min(portrait.width, portrait.height)*.7, ship, galleryTheme.Highlight, p)
	textX := portrait.x + portrait.width + 20*u
	textWidth := inner.x + inner.width - textX
	galleryText(screen, galleryFitText(ship.Name, textWidth, galleryDisplay, textScale), textX, inner.y+6*u, galleryDisplay, textScale, galleryTheme.Text)
	galleryText(screen, galleryFitText(ship.Role, textWidth, galleryLabel, textScale), textX, inner.y+44*u, galleryLabel, textScale, galleryTheme.Accent)
	description := galleryFitText(ship.Description, textWidth, galleryBody, textScale)
	galleryText(screen, description, textX, inner.y+78*u, galleryBody, textScale, galleryTheme.TextMuted)

	stats := []struct {
		label, value string
		amount       float32
	}{
		{"SPEED", fmt.Sprintf("%.0f GU/s", ship.Speed), float32(ship.Speed / 500)}, {"CARGO", fmt.Sprintf("%d CU", ship.CargoCapacity), float32(ship.CargoCapacity) / 100},
		{"HULL", fmt.Sprintf("%.0f", ship.MaxHull), float32(ship.MaxHull / 300)}, {"BATTERY", fmt.Sprintf("%.0f", ship.BatteryCapacity), float32(ship.BatteryCapacity / 300)},
		{"MINING", fmt.Sprintf("%.1f/s", ship.MiningSpeed), float32(ship.MiningSpeed / 10)}, {"RADIATION", fmt.Sprintf("%.1f", ship.RadiationResistance), float32(ship.RadiationResistance / 10)},
	}
	statsTop := max(inner.y+portraitH+18*u, inner.y+132*u)
	gap := 24 * u
	colWidth := (inner.width - gap) / 2
	for i, stat := range stats {
		column, row := i%2, i/2
		drawGalleryMeter(screen, rectangle{inner.x + float32(column)*(colWidth+gap), statsTop + float32(row)*34*u, colWidth, 30 * u}, stat.label, stat.value, stat.amount, galleryTheme.Accent, true, textScale)
	}

	primary, quiet := stationHangarActionRects(layout, u)
	actionY := primary.y
	owned := g.ownedShip(ship.ID)
	cost := gamecontent.InsuranceCost(contentShip(ship))
	action, enabled, _ := g.hangarAction(ship)
	if action == "PURCHASE SHIP" {
		action = "UNLOCK · " + galleryNumber(ship.CreditCost) + " CR"
	}
	if action == "SELECTED" {
		action = "CURRENT SHIP"
	}
	drawGalleryButton(screen, primary, action, galleryButtonPrimary, enabled, action == "CURRENT SHIP", textScale)
	_, insuranceEnabled := g.insuranceAction(ship, cost)
	insuranceVisible := cost > 0 && owned != nil && (insuranceEnabled || (!owned.Insured && ship.InsuranceMode != "never"))
	if insuranceVisible {
		drawGalleryButton(screen, quiet, "INSURE · "+galleryNumber(cost)+" CR", galleryButtonSecondary, insuranceEnabled, false, textScale)
	}
	status := rectangle{inner.x, actionY - 56*u, inner.width, 44 * u}
	if status.width > 40*u {
		drawGallerySurface(screen, status, galleryControlSurface(galleryTheme.SurfaceInteractive, galleryTheme.BorderQuiet))
		drawAdaptiveIcon(screen, rectangle{status.x + 8*u, status.y + 6*u, status.height - 12*u, status.height - 12*u}, adaptiveIconHull, galleryTheme.TextMuted)
		insuranceLabel := "NOT INSURED"
		tone := galleryTheme.TextMuted
		if owned != nil && owned.Insured {
			insuranceLabel = "INSURED · ONE RECOVERY"
			tone = galleryTheme.Accent
		}
		galleryTextVCenter(screen, galleryFitText(insuranceLabel, status.width-status.height-12*u, galleryCaption, textScale), rectangle{status.x + status.height + 4*u, status.y, status.width - status.height - 8*u, status.height}, galleryCaption, textScale, tone)
	}
}
