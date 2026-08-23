package uiprototype

import (
	"fmt"
	"image/color"
	"math"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/vector"
)

// The station replaces every legacy station window: the sell offer appears
// before the home views whenever the returned haul is worth anything, and the
// home views share one large glass panel over the living world.
//
// Input contract: only the panel itself blocks the pointer. A press on the
// visible world outside the panel dismisses the whole station surface and
// steers the ship, so leaving is always one deliberate click away.

const (
	stationHeaderH  = 74
	stationFooterH  = 76
	stationNavWidth = 212
	sellWindowWidth = 560
	summaryWindowH  = 340
)

type stationLayout struct {
	Panel, Header, CreditsChip, Close rect
	Content                           rect
	Nav                               []rect
	Footer                            rect
	Undock                            rect
}

var stationNavItems = []struct {
	label string
	icon  iconKind
	phase StationPhase
}{
	{"Hangar", iconShip, StationPhaseHangar},
	{"Profile", iconCrew, StationPhaseProfile},
	{"Leaderboards", iconTrophy, StationPhaseRanks},
}

// stationPanelLayout derives the complete home-panel geometry from the canvas
// and presentation scale. Keeping it pure lets alignment stay testable.
func stationPanelLayout(outsideWidth, outsideHeight int, s float32) stationLayout {
	w, h := float32(outsideWidth), float32(outsideHeight)
	panelWidth := min(1080*s, w-64)
	panelHeight := min(690*s, h-64)
	panel := rect{(w - panelWidth) / 2, (h - panelHeight) / 2, panelWidth, panelHeight}
	header := rect{panel.x, panel.y, panel.w, stationHeaderH * s}
	content := rect{panel.x, header.y + header.h, panel.w, panel.h - header.h - stationFooterH*s}
	footer := rect{panel.x, content.y + content.h, panel.w, stationFooterH * s}
	closeSize := theme.Components.IconButtonSize * s
	close := rect{header.x + header.w - closeSize - 16*s, header.y + (header.h-closeSize)/2, closeSize, closeSize}
	chipWidth := 218 * s
	layout := stationLayout{
		Panel: panel, Header: header,
		CreditsChip: rect{close.x - 12*s - chipWidth, header.y + (header.h-46*s)/2, chipWidth, 46 * s},
		Close:       close,
		Content:     rect{content.x + 24*s, content.y, content.w - 48*s, content.h},
		Footer:      footer,
		Undock:      rect{footer.x + footer.w - 196*s - 24*s, footer.y + (footer.h-50*s)/2, 196 * s, 50 * s},
	}
	navWidth := min(stationNavWidth*s, layout.Content.w*.3)
	for i := range stationNavItems {
		layout.Nav = append(layout.Nav, rect{
			layout.Content.x, layout.Content.y + 8*s + float32(i)*(46*s+10*s),
			navWidth, 46 * s,
		})
	}
	listX := layout.Content.x + navWidth + 20*s
	layout.Content = rect{listX, layout.Content.y, layout.Content.x + layout.Content.w - listX, layout.Content.h}
	return layout
}

func (a *App) drawStationWorkspace(screen *ebiten.Image) {
	a.drawSurfaceDim(screen, 132)
	switch a.expedition.Phase {
	case StationPhaseSell:
		a.drawSellCargoWindow(screen)
	case StationPhaseSold:
		a.drawSaleSummaryWindow(screen)
	default:
		a.drawStationHome(screen)
	}
}

func (a *App) drawSurfaceDim(screen *ebiten.Image, alpha uint8) {
	a.fillOn(screen, rect{0, 0, float32(a.outsideWidth), float32(a.outsideHeight)}, color.RGBA{R: 2, G: 8, B: 12, A: alpha})
}

func (a *App) drawStationHome(screen *ebiten.Image) {
	s := a.expeditionUIScale()
	layout := stationPanelLayout(a.outsideWidth, a.outsideHeight, s)
	a.blockUI(layout.Panel)
	a.drawSurface(screen, layout.Panel, panelSurface())

	a.labelRole(screen, "STATION", layout.Header.x+24*s, layout.Header.y+18*s, typeTitle, theme.Text)
	a.labelRole(screen, "Crystal Reach · safe zone", layout.Header.x+24*s, layout.Header.y+46*s, typeCaption, theme.TextMuted)
	a.drawCreditsChip(screen, layout.CreditsChip, a.expedition.Credits, s)
	a.drawIconButton(screen, layout.Close, iconClose, false, false)
	a.click(layout.Close, func() { a.expedition.CloseWorkspace() })

	for i, item := range stationNavItems {
		bounds := layout.Nav[i]
		active := item.phase == a.expedition.Phase
		a.drawNavigationAction(screen, bounds, item.label, item.icon, choose(active, buttonSecondary, buttonQuiet), false)
		if active {
			a.fillPill(screen, rect{bounds.x - 10*s, bounds.y + 8*s, 3, bounds.h - 16*s}, theme.Accent)
		}
		phase := item.phase
		a.click(bounds, func() { a.expedition.Phase = phase })
	}

	switch a.expedition.Phase {
	case StationPhaseProfile:
		a.drawProfileView(screen, layout.Content, s)
	case StationPhaseRanks:
		a.drawRanksView(screen, layout.Content, s)
	default:
		a.drawHangarView(screen, layout.Content, s)
	}

	a.drawStyledButton(screen, layout.Undock, "UNDOCK", buttonPrimary, a.pointerState(layout.Undock, false, false))
	a.click(layout.Undock, func() {
		a.expedition.Undock()
		a.hasWorldDestination = false
	})
}

func (a *App) drawCreditsChip(screen *ebiten.Image, bounds rect, credits int, s float32) {
	a.drawSurface(screen, bounds, controlSurface(theme.CanvasRaised, theme.BorderQuiet))
	a.drawIcon(screen, rect{bounds.x + 8*s, bounds.y, bounds.h, bounds.h}, iconCredit, theme.Accent)
	a.labelRoleRightVerticallyCentered(screen, formatCredits(credits)+" CR", rect{bounds.x + bounds.h, bounds.y, bounds.w - bounds.h - 14*s, bounds.h}, typeMono, theme.Text)
}

func (a *App) drawHangarView(screen *ebiten.Image, area rect, s float32) {
	listWidth := min(300*s, area.w*.36)
	detailGap := 20 * s
	detail := rect{area.x + listWidth + detailGap, area.y, area.w - listWidth - detailGap, area.h}
	list := rect{area.x, area.y, listWidth, area.h}

	rowHeight := 92 * s
	for i := range a.expedition.Fleet {
		ship := a.expedition.Fleet[i]
		bounds := rect{list.x, list.y + float32(i)*(rowHeight+8*s), list.w, rowHeight}
		a.drawShipRow(screen, bounds, ship, s)
		shipID := ship.ID
		a.click(bounds, func() { a.expedition.InspectShip(shipID) })
	}

	a.drawHangarDetail(screen, detail, s)
}

// drawShipRow paints one fleet entry. Inspection is separate from the flight
// choice: clicking a row always shows its details, selecting happens through
// the detail pane's own action.
func (a *App) drawShipRow(screen *ebiten.Image, bounds rect, ship StationShip, s float32) {
	inspected := a.expedition.inspectedShip()
	highlighted := inspected != nil && inspected.ID == ship.ID
	state := a.pointerState(bounds, highlighted, false)
	fill := choose(highlighted, mixColor(theme.SurfaceInteractive, theme.AccentSoft, .48), theme.SurfaceInteractive)
	border := choose(highlighted, theme.Accent, theme.BorderQuiet)
	if state.Hovered && !highlighted {
		fill, border = theme.SurfaceHover, theme.Border
	}
	a.drawSurface(screen, bounds, surfaceStyle{Fill: fill, Border: border, Radius: theme.RadiusCard})
	if ship.Selected {
		a.fillPill(screen, rect{bounds.x + 6*s, bounds.y + 12*s, 3, bounds.h - 24*s}, theme.Accent)
	}
	portrait := rect{bounds.x + 14*s, bounds.y + 10*s, bounds.h - 20*s, bounds.h - 20*s}
	a.drawShipPortrait(screen, portrait, shipVariant(ship.ID), choose(ship.Owned, portraitOwned, portraitLocked))
	textX := portrait.x + portrait.w + 14*s
	a.labelRole(screen, ship.Name, textX, bounds.y+16*s, typeHeading, choose(ship.Owned, theme.Text, theme.TextMuted))
	tone := theme.TextMuted
	if !ship.Owned {
		tone = theme.Warning
	}
	a.labelRole(screen, choose(ship.Owned, ship.Role, "LOCKED · "+ship.Role), textX, bounds.y+42*s, typeCaption, tone)
	status := ""
	switch {
	case !ship.Owned:
		status = formatCredits(ship.Price) + " CR"
	case ship.Category == insuranceUnlimited:
		status = "UNLIMITED INSURANCE"
	case !ship.Insured && ship.Category != insuranceNever:
		status = "NO ACTIVE INSURANCE"
	default:
		status = "INSURED"
	}
	if ship.Selected {
		status += " · CURRENT"
	}
	a.labelRole(screen, status, textX, bounds.y+62*s, typeCaption, theme.TextMuted)
}

func (a *App) drawHangarDetail(screen *ebiten.Image, area rect, s float32) {
	a.drawSurface(screen, area, surfaceStyle{Fill: theme.CanvasRaised, Border: theme.BorderQuiet, Radius: theme.RadiusPanel})
	padding := 22 * s
	inner := rect{area.x + padding, area.y + padding, area.w - 2*padding, area.h - 2*padding}
	ship := a.expedition.inspectedShip()
	if ship == nil {
		return
	}

	portraitHeight := min(190*s, inner.h*.42)
	portrait := rect{inner.x, inner.y, min(300*s, inner.w*.42), portraitHeight}
	a.drawShipPortraitLarge(screen, portrait, shipVariant(ship.ID))

	textX := portrait.x + portrait.w + 20*s
	a.labelRole(screen, ship.Name, textX, inner.y+6*s, typeDisplay, theme.Text)
	a.labelRole(screen, ship.Role, textX, inner.y+44*s, typeLabel, theme.Accent)
	measure := func(value string) float32 {
		width, _ := a.labelRoleMeasure(value, typeBody)
		return float32(width)
	}
	lineWidth := inner.x + inner.w - textX
	y := inner.y + 78*s
	for _, line := range wrapLines(measure, ship.Description, lineWidth, 3) {
		a.labelRole(screen, line, textX, y, typeBody, theme.TextMuted)
		y += 24 * s
	}

	statsTop := max(inner.y+portraitHeight+18*s, y+10*s)
	columnGap := 24 * s
	columnWidth := (inner.w - columnGap) / 2
	for i, label := range stationStatLabels {
		col, row := i%2, i/2
		a.drawStatRow(screen, rect{
			inner.x + float32(col)*(columnWidth+columnGap), statsTop + float32(row)*34*s,
			columnWidth, 30 * s,
		}, label, fmt.Sprintf("%d%%", int(math.Round(float64(ship.Stats[i])*100))), ship.Stats[i], theme.Accent, s)
	}

	actionHeight := 48 * s
	actionY := inner.y + inner.h - actionHeight
	measureHistory := func(value string) float32 {
		width, _ := a.labelRoleMeasure(value, typeCaption)
		return float32(width)
	}
	historyLines := wrapJoinedItems(measureHistory, ship.History[:], " · ", inner.w, 2)
	lineHeight := 22 * s
	for i, line := range historyLines {
		lineY := actionY - float32(len(historyLines)-i)*lineHeight - 8*s
		a.labelRoleVerticallyCentered(screen, line, rect{inner.x, lineY, inner.w, lineHeight}, typeCaption, theme.TextMuted)
	}
	actionWidth := min(250*s, inner.w*.42)
	primary := rect{inner.x + inner.w - actionWidth, actionY, actionWidth, actionHeight}
	quietWidth := min(170*s, inner.w*.26)
	quiet := rect{primary.x - 12*s - quietWidth, actionY, quietWidth, actionHeight}
	shipID := ship.ID

	if ship.Owned {
		statusRight := choose(ship.Insurable(), quiet.x-12*s, primary.x-12*s)
		a.drawInsuranceStatus(screen, rect{inner.x, actionY, statusRight - inner.x, actionHeight}, *ship, s)
		if ship.Selected {
			a.drawStyledButton(screen, primary, "CURRENT SHIP", buttonSecondary, a.pointerState(primary, true, true))
		} else {
			a.drawStyledButton(screen, primary, "SELECT SHIP", buttonPrimary, a.pointerState(primary, false, false))
			a.click(primary, func() { a.expedition.SelectShip(shipID) })
		}
		if ship.Insurable() {
			affordable := a.expedition.Credits >= ship.InsuranceCost()
			a.drawStyledButton(screen, quiet, fmt.Sprintf("INSURE %d CR", ship.InsuranceCost()), buttonSecondary, a.pointerState(quiet, false, !affordable))
			if affordable {
				a.click(quiet, func() { a.expedition.InsureShip(shipID) })
			}
		}
	} else {
		a.labelRoleVerticallyCentered(screen, ship.Requirement, rect{inner.x, actionY, quiet.x - 12*s - inner.x, actionHeight}, typeCaption, theme.Warning)
		affordable := a.expedition.Credits >= ship.Price
		a.drawStyledButton(screen, primary, fmt.Sprintf("UNLOCK · %d CR", ship.Price), buttonPrimary, a.pointerState(primary, false, !affordable))
		if affordable {
			a.click(primary, func() { a.expedition.PurchaseShip(shipID) })
		}
	}
}

func (a *App) drawInsuranceStatus(screen *ebiten.Image, bounds rect, ship StationShip, s float32) {
	a.drawSurface(screen, bounds, surfaceStyle{Fill: theme.SurfaceInteractive, Border: theme.BorderQuiet, Radius: theme.RadiusControl})
	a.drawIcon(screen, rect{bounds.x + 8*s, bounds.y, bounds.h, bounds.h}, iconHelp, choose(ship.Insured, theme.Accent, theme.TextMuted))
	a.labelRoleVerticallyCentered(screen, ship.InsuranceLabel(), rect{bounds.x + bounds.h + 4*s, bounds.y, bounds.w - bounds.h - 8*s, bounds.h}, typeCaption, choose(ship.Insured, theme.Text, theme.TextMuted))
}

// joinNonEmpty concatenates the present entries of a sparse string array.
func joinNonEmpty(values []string, separator string) string {
	joined := ""
	for _, value := range values {
		if value == "" {
			continue
		}
		if joined != "" {
			joined += separator
		}
		joined += value
	}
	return joined
}

// wrapJoinedItems keeps each short record intact while fitting the combined
// caption into bounded rows. If even the final allowed row cannot contain all
// remaining records, it is shortened with an ellipsis instead of escaping its
// card.
func wrapJoinedItems(measure func(string) float32, values []string, separator string, maxWidth float32, limit int) []string {
	items := make([]string, 0, len(values))
	for _, value := range values {
		if value != "" {
			items = append(items, value)
		}
	}
	if len(items) == 0 || limit <= 0 || maxWidth <= 0 {
		return nil
	}

	lines := make([]string, 0, limit)
	current := ""
	for i, item := range items {
		candidate := item
		if current != "" {
			candidate = current + separator + item
		}
		if measure(candidate) <= maxWidth {
			current = candidate
			continue
		}
		if current == "" {
			current = fitTextToWidth(measure, item, maxWidth)
			continue
		}
		if len(lines) == limit-1 {
			remainder := candidate
			for _, trailing := range items[i+1:] {
				remainder += separator + trailing
			}
			lines = append(lines, fitTextToWidth(measure, remainder, maxWidth))
			return lines
		}
		lines = append(lines, current)
		current = item
	}
	if current != "" && len(lines) < limit {
		lines = append(lines, fitTextToWidth(measure, current, maxWidth))
	}
	return lines
}

func fitTextToWidth(measure func(string) float32, value string, maxWidth float32) string {
	if measure(value) <= maxWidth {
		return value
	}
	const ellipsis = "…"
	runes := []rune(value)
	for len(runes) > 0 {
		runes = runes[:len(runes)-1]
		candidate := string(runes) + ellipsis
		if measure(candidate) <= maxWidth {
			return candidate
		}
	}
	return ""
}

func (a *App) drawProfileView(screen *ebiten.Image, area rect, s float32) {
	profile := sampleStationProfile(a.expedition.Fleet)
	cardWidth := min(360*s, area.w*.4)
	gap := 20 * s
	card := rect{area.x, area.y, cardWidth, area.h}
	column := rect{area.x + cardWidth + gap, area.y, area.w - cardWidth - gap, area.h}
	padding := 22 * s

	a.drawSurface(screen, card, surfaceStyle{Fill: theme.CanvasRaised, Border: theme.BorderQuiet, Radius: theme.RadiusPanel})
	initials := rect{card.x + padding, card.y + padding, 84 * s, 84 * s}
	a.drawSurface(screen, initials, surfaceStyle{Fill: mixColor(theme.SurfaceInteractive, theme.AccentSoft, .4), Border: theme.Accent, Radius: initials.w / 2, Glow: true})
	a.labelRoleCentered(screen, "MV", initials, typeTitle, theme.Text)
	textX := initials.x + initials.w + 18*s
	a.labelRole(screen, profile.Name, textX, card.y+padding+8*s, typeTitle, theme.Text)
	a.labelRole(screen, profile.Title, textX, card.y+padding+40*s, typeLabel, theme.Accent)
	rows := []struct{ label, value string }{
		{"CURRENT SHIP", profile.CurrentShip},
		{"LIFETIME SCORE", formatCredits(a.expedition.LifetimeScore) + " CR"},
		{"CREDITS", formatCredits(a.expedition.Credits) + " CR"},
		{"EXPLORATION", profile.Exploration},
		{"FAVOURITE BIOME", profile.FavouriteBiome},
	}
	rowY := card.y + padding + 84*s + 28*s
	for _, row := range rows {
		a.labelRole(screen, row.label, card.x+padding, rowY, typeCaption, theme.TextMuted)
		a.labelRole(screen, row.value, card.x+padding, rowY+22*s, typeBody, theme.Text)
		rowY += 58 * s
	}

	a.drawSurface(screen, column, surfaceStyle{Fill: theme.SurfaceRaised, Border: theme.BorderQuiet, Radius: theme.RadiusPanel})
	a.labelRole(screen, "PROGRESS", column.x+padding, column.y+padding, typeLabel, theme.TextMuted)
	a.drawStatRow(screen, rect{column.x + padding, column.y + padding + 32*s, column.w - 2*padding, 30 * s}, "Discoveries", "14 / 40", 14/40., theme.Accent, s)
	a.drawStatRow(screen, rect{column.x + padding, column.y + padding + 68*s, column.w - 2*padding, 30 * s}, "Ships collected", "3 / 12", 3/12., theme.Accent, s)
	a.labelRole(screen, profile.Exploration, column.x+padding, column.y+padding+116*s, typeCaption, theme.TextMuted)

	a.labelRole(screen, "LATEST ACHIEVEMENTS", column.x+padding, column.y+padding+150*s, typeLabel, theme.TextMuted)
	for i, achievement := range profile.Achievements {
		row := rect{column.x + padding, column.y + padding + 182*s + float32(i)*44*s, column.w - 2*padding, 38 * s}
		a.drawSurface(screen, row, surfaceStyle{Fill: theme.SurfaceInteractive, Border: theme.BorderQuiet, Radius: theme.RadiusSmall})
		a.drawIcon(screen, rect{row.x + 4*s, row.y, row.h, row.h}, iconCheck, theme.Accent)
		a.labelRoleVerticallyCentered(screen, achievement, rect{row.x + row.h + 8*s, row.y, row.w - row.h - 12*s, row.h}, typeCaption, theme.Text)
	}
}

func (a *App) drawRanksView(screen *ebiten.Image, area rect, s float32) {
	categoriesWidth := min(760*s, area.w)
	categoriesHeight := theme.Components.ControlHeight * s
	a.drawSegmentedControl(screen, rect{area.x, area.y, categoriesWidth, categoriesHeight}, stationRankCategories, a.expedition.RankView)
	segmentWidth := categoriesWidth / float32(len(stationRankCategories))
	for i := range stationRankCategories {
		segment := rect{area.x + float32(i)*segmentWidth, area.y, segmentWidth, categoriesHeight}
		index := i
		a.click(segment, func() { a.expedition.RankView = index })
	}

	rows := stationRankRows(a.expedition.RankView)
	listTop := area.y + categoriesHeight + 22*s
	rowHeight := 52 * s
	for i, row := range rows {
		bounds := rect{area.x, listTop + float32(i)*(rowHeight+8*s), categoriesWidth, rowHeight}
		a.drawRankRow(screen, bounds, i+1, row, s)
	}
	if selfRank := selfRankIndex(rows); selfRank >= 0 {
		a.labelRole(screen, fmt.Sprintf("YOUR RANK · %d OF %d", selfRank+1, len(rows)), area.x, listTop+float32(len(rows))*(rowHeight+8*s)+10*s, typeCaption, theme.Accent)
	}
}

func selfRankIndex(rows []StationRankRow) int {
	for i, row := range rows {
		if row.Self {
			return i
		}
	}
	return -1
}

func (a *App) drawRankRow(screen *ebiten.Image, bounds rect, rank int, row StationRankRow, s float32) {
	state := a.pointerState(bounds, row.Self, false)
	fill := choose(row.Self, mixColor(theme.SurfaceInteractive, theme.AccentSoft, .48), theme.SurfaceInteractive)
	border := choose(row.Self, theme.Accent, theme.BorderQuiet)
	if state.Hovered && !row.Self {
		fill, border = theme.SurfaceHover, theme.Border
	}
	a.drawSurface(screen, bounds, surfaceStyle{Fill: fill, Border: border, Radius: theme.RadiusControl})
	badge := rect{bounds.x + 12*s, bounds.y + (bounds.h-32*s)/2, 32 * s, 32 * s}
	a.drawSurface(screen, badge, controlSurface(theme.CanvasRaised, theme.BorderQuiet))
	a.labelRoleCentered(screen, fmt.Sprintf("%d", rank), badge, typeLabel, choose(row.Self, theme.Accent, theme.TextMuted))
	nameColor := choose(row.Self, theme.Text, theme.TextMuted)
	if row.Self {
		nameColor = theme.Text
	}
	a.labelRoleVerticallyCentered(screen, row.Name, rect{badge.x + badge.w + 14*s, bounds.y, bounds.w - badge.w - 180*s, bounds.h}, typeBody, nameColor)
	valueWidth, _ := a.labelRoleMeasure(row.Value, typeMono)
	a.labelRoleRightVerticallyCentered(screen, row.Value, rect{bounds.x + bounds.w - float32(valueWidth) - 16*s, bounds.y, float32(valueWidth), bounds.h}, typeMono, choose(row.Self, theme.Accent, theme.Text))
}

// drawSellCargoWindow is the minimal offer shown before any other station
// view whenever the hold contains something worth selling.
func (a *App) drawSellCargoWindow(screen *ebiten.Image) {
	s := a.expeditionUIScale()
	w, h := float32(a.outsideWidth), float32(a.outsideHeight)
	panelWidth := min(sellWindowWidth*s, w-64)
	rowStep := 52 * s
	panelHeight := 96*s + rowStep*float32(len(a.expedition.CargoItems)) + 60*s + 124*s
	panel := rect{(w - panelWidth) / 2, (h - panelHeight) / 2, panelWidth, panelHeight}
	a.blockUI(panel)
	a.drawSurface(screen, panel, panelSurface())

	a.labelRole(screen, "SELL CARGO", panel.x+24*s, panel.y+20*s, typeTitle, theme.Text)
	a.labelRole(screen, "Docked at Crystal Reach", panel.x+24*s, panel.y+50*s, typeCaption, theme.TextMuted)
	close := rect{panel.x + panel.w - 58*s, panel.y + 14*s, 42 * s, 42 * s}
	a.drawIconButton(screen, close, iconClose, false, false)
	a.click(close, func() { a.expedition.DeferSelling() })

	total := cargoManifestValue(a.expedition.CargoItems)
	y := panel.y + 86*s
	for _, item := range a.expedition.CargoItems {
		a.drawCargoRow(screen, rect{panel.x + 20*s, y, panel.w - 40*s, rowStep - 10*s}, item, s)
		y += rowStep
	}

	dividerY := y + 8*s
	a.strokeLine(screen, panel.x+24*s, dividerY, panel.x+panel.w-24*s, dividerY, 1, theme.Border, false)
	a.labelRoleVerticallyCentered(screen, "TOTAL VALUE", rect{panel.x + 24*s, dividerY + 6*s, panel.w * .5, 52 * s}, typeLabel, theme.TextMuted)
	totalValue := formatCredits(total) + " CR"
	valueWidth, _ := a.labelRoleMeasure(totalValue, typeDisplay)
	a.labelRoleRightVerticallyCentered(screen, totalValue, rect{panel.x + panel.w - 24*s - float32(valueWidth), dividerY + 2*s, float32(valueWidth), 56 * s}, typeDisplay, theme.Accent)

	buttonWidth := panel.w - 48*s
	later := rect{panel.x + 24*s, panel.y + panel.h - 64*s - 54*s, buttonWidth, 42 * s}
	sell := rect{panel.x + 24*s, panel.y + panel.h - 64*s, buttonWidth, 52 * s}
	a.drawStyledButton(screen, later, "NOT NOW", buttonQuiet, a.pointerState(later, false, false))
	a.click(later, func() { a.expedition.DeferSelling() })
	a.drawStyledButton(screen, sell, fmt.Sprintf("SELL ALL CARGO · %s CR", formatCredits(total)), buttonPrimary, a.pointerState(sell, false, false))
	a.click(sell, func() { a.expedition.SellCargo() })
}

func (a *App) drawCargoRow(screen *ebiten.Image, bounds rect, item StationCargoItem, s float32) {
	a.drawSurface(screen, bounds, surfaceStyle{Fill: theme.CanvasRaised, Border: theme.BorderQuiet, Radius: theme.RadiusControl})
	dotTone := choose(item.Rare, theme.Warning, theme.Accent)
	a.fillCircle(screen, bounds.x+16*s, bounds.y+bounds.h/2, 5*s, dotTone, true)

	// Right-to-left placement keeps every column clear of the next one even at
	// compact widths: value, quantity×price, optional discovery pill.
	lineValue := formatCredits(item.Quantity*item.UnitPrice) + " CR"
	valueWidth, _ := a.labelRoleMeasure(lineValue, typeMono)
	unitText := fmt.Sprintf("%d × %d", item.Quantity, item.UnitPrice)
	unitWidth, _ := a.labelRoleMeasure(unitText, typeCaption)
	rightEdge := bounds.x + bounds.w - 16*s
	a.labelRoleRightVerticallyCentered(screen, lineValue, rect{rightEdge - float32(valueWidth), bounds.y, float32(valueWidth), bounds.h}, typeMono, choose(item.Rare, theme.Warning, theme.Text))
	unitsRight := rightEdge - float32(valueWidth) - 20*s
	a.labelRoleRightVerticallyCentered(screen, unitText, rect{unitsRight - float32(unitWidth), bounds.y, float32(unitWidth), bounds.h}, typeCaption, theme.TextMuted)

	leftEnd := unitsRight - float32(unitWidth) - 12*s
	if item.Discovery {
		pillText := "NEW"
		measuredPill, _ := a.labelRoleMeasure(pillText, typeCaption)
		pillWidth := float32(measuredPill) + 18*s
		pill := rect{leftEnd - pillWidth, bounds.y + (bounds.h-24*s)/2, pillWidth, 24 * s}
		a.drawSurface(screen, pill, surfaceStyle{Fill: theme.SurfaceRaised, Border: mixColor(theme.BorderQuiet, theme.Warning, .5), Radius: pill.h / 2})
		a.labelRoleCentered(screen, pillText, pill, typeCaption, theme.Warning)
		leftEnd = pill.x - 12*s
	}

	nameWidth, _ := a.labelRoleMeasure(item.Name, typeLabel)
	a.labelRoleVerticallyCentered(screen, item.Name, rect{bounds.x + 32*s, bounds.y, float32(nameWidth) + 4*s, bounds.h}, typeLabel, theme.Text)
	familyText := fmt.Sprintf("%s · %d CU", item.Family, item.Quantity)
	familyBounds := rect{bounds.x + 32*s + float32(nameWidth) + 12*s, bounds.y, max(0, leftEnd-(bounds.x+32*s+float32(nameWidth)+12*s)-8*s), bounds.h}
	a.labelRoleVerticallyCentered(screen, familyText, familyBounds, typeCaption, theme.TextMuted)
}

// drawSaleSummaryWindow celebrates the completed haul once, then hands
// attention back to the station.
func (a *App) drawSaleSummaryWindow(screen *ebiten.Image) {
	s := a.expeditionUIScale()
	w, h := float32(a.outsideWidth), float32(a.outsideHeight)
	panelWidth := min(sellWindowWidth*s, w-64)
	panelHeight := min(summaryWindowH*s, h-64)
	panel := rect{(w - panelWidth) / 2, (h - panelHeight) / 2, panelWidth, panelHeight}
	a.blockUI(panel)
	a.drawSurface(screen, panel, panelSurface())
	record := a.expedition.LastSale

	a.labelRoleCentered(screen, "CARGO SOLD", rect{panel.x, panel.y + 36*s, panel.w, 30 * s}, typeLabel, theme.TextMuted)
	a.labelRoleCentered(screen, "+"+formatCredits(record.Credits)+" CR", rect{panel.x, panel.y + 74*s, panel.w, 56 * s}, typeDisplay, theme.Accent)
	a.labelRoleCentered(
		screen,
		fmt.Sprintf("Lifetime score +%s · now %s CR", formatCredits(record.ScoreGained), formatCredits(a.expedition.LifetimeScore)),
		rect{panel.x, panel.y + 142*s, panel.w, 28 * s}, typeBody, theme.TextMuted,
	)

	if names := record.DiscoveryNames(); names != "" {
		chip := rect{panel.x + panel.w/2 - 160*s, panel.y + 190*s, 320 * s, 40 * s}
		a.drawTransientGain(screen, chip, "NEW DISCOVERY · "+names, true)
	}

	continueButton := rect{panel.x + panel.w/2 - 140*s, panel.y + panel.h - 78*s, 280 * s, 52 * s}
	a.drawStyledButton(screen, continueButton, "CONTINUE TO STATION", buttonPrimary, a.pointerState(continueButton, false, false))
	a.click(continueButton, func() { a.expedition.DismissSaleSummary() })
}

// drawStatRow is the shared labelled meter row for dense statistics. Label and
// exact value share the top line; the thin track sits on the row's baseline.
func (a *App) drawStatRow(screen *ebiten.Image, bounds rect, label, value string, amount float32, tone color.RGBA, s float32) {
	amount = max(float32(0), min(float32(1), amount))
	a.labelRoleVerticallyCentered(screen, label, rect{bounds.x, bounds.y, bounds.w * .62, 20 * s}, typeCaption, theme.TextMuted)
	valueWidth, _ := a.labelRoleMeasure(value, typeCaption)
	a.labelRoleRightVerticallyCentered(screen, value, rect{bounds.x + bounds.w - float32(valueWidth), bounds.y, float32(valueWidth), 20 * s}, typeMono, theme.Text)
	track := rect{bounds.x, bounds.y + 24*s, bounds.w, 5 * s}
	a.fillPill(screen, track, theme.CanvasRaised)
	if amount > 0 {
		a.fillPill(screen, rect{track.x, track.y, max(track.h, track.w*amount), track.h}, tone)
	}
}

// wrapText breaks a single-line string into at most limit measured lines,
// preferring word boundaries.
func wrapLines(measure func(string) float32, value string, maxWidth float32, limit int) []string {
	lines := []string{}
	current := ""
	for _, word := range splitWords(value) {
		candidate := word
		if current != "" {
			candidate = current + " " + word
		}
		if measure(candidate) <= maxWidth || current == "" {
			current = candidate
			continue
		}
		lines = append(lines, current)
		if len(lines) == limit {
			return lines
		}
		current = word
	}
	if len(lines) < limit && current != "" {
		lines = append(lines, current)
	}
	return lines
}

func splitWords(value string) []string {
	words := []string{}
	current := ""
	for _, char := range value {
		if char == ' ' {
			if current != "" {
				words = append(words, current)
				current = ""
			}
			continue
		}
		current += string(char)
	}
	if current != "" {
		words = append(words, current)
	}
	return words
}

type portraitMood uint8

const (
	portraitOwned portraitMood = iota
	portraitLocked
)

func shipVariant(id string) int {
	variants := map[string]int{"falcon": 0, "bee": 1, "turtle": 2, "whale": 3, "spider": 4}
	if variant, ok := variants[id]; ok {
		return variant
	}
	return 0
}

// drawShipPortrait renders the shared small ship silhouette used by hangar
// rows. Locked hulls render as quiet outlines so ownership reads instantly.
func (a *App) drawShipPortrait(screen *ebiten.Image, bounds rect, variant int, mood portraitMood) {
	a.drawSurface(screen, bounds, surfaceStyle{Fill: theme.CanvasRaised, Border: theme.BorderQuiet, Radius: theme.RadiusControl})
	size := min(bounds.w, bounds.h)
	center := [2]float32{bounds.x + bounds.w/2, bounds.y + bounds.h/2}
	bodyColor := choose(mood == portraitLocked, mixColor(theme.SurfaceInteractive, theme.CanvasRaised, .55), theme.SurfaceInteractive)
	lineColor := choose(mood == portraitLocked, theme.TextDisabled, theme.Highlight)
	a.renderShipShape(screen, center, variant, size*.36, bodyColor, lineColor, mood)
}

// drawShipPortraitLarge is the detail-pane variant of the shared portrait
// primitive. Same shapes, larger stage, engine glow for owned hulls.
func (a *App) drawShipPortraitLarge(screen *ebiten.Image, bounds rect, variant int) {
	a.drawSurface(screen, bounds, surfaceStyle{Fill: theme.CanvasRaised, Border: theme.BorderQuiet, Radius: theme.RadiusPanel, EdgeLight: true})
	size := min(bounds.w, bounds.h)
	center := [2]float32{bounds.x + bounds.w/2, bounds.y + bounds.h/2}
	glow := premultipliedRGBA(theme.Glow.R, theme.Glow.G, theme.Glow.B, 40)
	a.fillCircle(screen, center[0], center[1], size*.33, glow, true)
	a.renderShipShape(screen, center, variant, size*.34, theme.SurfaceInteractive, theme.Highlight, portraitOwned)
}

func (a *App) renderShipShape(screen *ebiten.Image, center [2]float32, variant int, radius float32, fill, line color.RGBA, mood portraitMood) {
	s := float32(a.renderScale)
	point := func(x, y float32) (float32, float32) { return (center[0] + x*radius) * s, (center[1] + y*radius) * s }
	fillPath := func(points [][2]float32) {
		var path vector.Path
		for i, p := range points {
			px, py := point(p[0], p[1])
			if i == 0 {
				path.MoveTo(px, py)
				continue
			}
			path.LineTo(px, py)
		}
		path.Close()
		op := &vector.DrawPathOptions{AntiAlias: true}
		op.ColorScale.ScaleWithColor(fill)
		vector.FillPath(screen, &path, nil, op)
		stroke := &vector.DrawPathOptions{AntiAlias: true}
		stroke.ColorScale.ScaleWithColor(line)
		vector.StrokePath(screen, &path, &vector.StrokeOptions{Width: 1.4 * s, LineJoin: vector.LineJoinRound}, stroke)
	}
	linePath := func(points [][2]float32) {
		var path vector.Path
		for i, p := range points {
			px, py := point(p[0], p[1])
			if i == 0 {
				path.MoveTo(px, py)
				continue
			}
			path.LineTo(px, py)
		}
		op := &vector.DrawPathOptions{AntiAlias: true}
		op.ColorScale.ScaleWithColor(line)
		vector.StrokePath(screen, &path, &vector.StrokeOptions{Width: 1.4 * s, LineCap: vector.LineCapRound, LineJoin: vector.LineJoinRound}, op)
	}
	engine := func(x, y float32) {
		if mood == portraitLocked {
			return
		}
		ex, ey := point(x, y)
		a.fillCircle(screen, ex/s, ey/s, radius*.09, premultipliedRGBA(55, 205, 226, 130), true)
	}
	switch variant {
	case 1: // Bee: compact round hull with drill nose and stripes.
		bx, by := point(0, .12)
		a.fillCircle(screen, bx/s, by/s, radius*.6, fill, true)
		a.strokeCircle(screen, bx/s, by/s, radius*.6, 1.4*s, line, true)
		fillPath([][2]float32{{0, -.92}, {.28, -.32}, {-.28, -.32}})
		linePath([][2]float32{{-.46, .08}, {.46, .08}})
		linePath([][2]float32{{-.38, .4}, {.38, .4}})
		engine(0, .74)
	case 2: // Turtle: heavy dome with skirt.
		tx, ty := point(0, -.04)
		a.fillCircle(screen, tx/s, ty/s, radius*.66, fill, true)
		a.strokeCircle(screen, tx/s, ty/s, radius*.66, 1.4*s, line, true)
		fillPath([][2]float32{{-.8, .28}, {.8, .28}, {.6, .66}, {-.6, .66}})
		linePath([][2]float32{{-.38, -.46}, {-.16, -.62}})
		engine(-.38, .66)
		engine(.38, .66)
	case 3: // Whale: long hull with cargo pods.
		fillPath([][2]float32{{-.95, -.08}, {-.55, -.4}, {.45, -.4}, {.96, -.04}, {.68, .4}, {-.6, .4}})
		wx1, wy1 := point(-.26, .02)
		wx2, wy2 := point(.3, .02)
		podFill := mixColor(fill, theme.AccentSoft, .5)
		a.fillCircle(screen, wx1/s, wy1/s, radius*.22, podFill, true)
		a.strokeCircle(screen, wx1/s, wy1/s, radius*.22, 1.2*s, line, true)
		a.fillCircle(screen, wx2/s, wy2/s, radius*.22, podFill, true)
		a.strokeCircle(screen, wx2/s, wy2/s, radius*.22, 1.2*s, line, true)
		engine(-.82, .28)
	case 4: // Spider: hub with reach legs and drill spine.
		hx, hy := point(0, .18)
		a.fillCircle(screen, hx/s, hy/s, radius*.28, fill, true)
		a.strokeCircle(screen, hx/s, hy/s, radius*.28, 1.4*s, line, true)
		linePath([][2]float32{{0, -.1}, {0, -.82}})
		linePath([][2]float32{{-.12, .3}, {-.58, .55}, {-.96, .78}})
		linePath([][2]float32{{.12, .3}, {.58, .55}, {.96, .78}})
		linePath([][2]float32{{-.14, -.04}, {-.52, -.38}})
		linePath([][2]float32{{.14, -.04}, {.52, -.38}})
		nx, ny := point(0, -.82)
		a.fillCircle(screen, nx/s, ny/s, radius*.07, theme.Accent, true)
	default: // Falcon: swept dart with twin booms.
		fillPath([][2]float32{{0, -.92}, {.3, .05}, {.86, .58}, {.34, .48}, {.2, .86}, {-.2, .86}, {-.34, .48}, {-.86, .58}, {-.3, .05}})
		cx, cy := point(0, -.3)
		a.fillCircle(screen, cx/s, cy/s, radius*.09, theme.Accent, true)
		engine(-.12, .86)
		engine(.12, .86)
	}
}
