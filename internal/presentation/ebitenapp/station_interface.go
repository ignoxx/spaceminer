package ebitenapp

import (
	"context"
	"fmt"
	"image/color"
	"sort"
	"strings"
	"time"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/vector"
	gamecontent "github.com/ignoxx/spaceminer/internal/content"
	"github.com/ignoxx/spaceminer/internal/presentation"
	"github.com/ignoxx/spaceminer/internal/session"
	spaceminerpb "github.com/ignoxx/spaceminer/proto/spaceminer/v1"
)

var stationTabs = []string{"TRADE", "SHIPS", "LOG"}
var leaderboardCategories = []string{"lifetime_score", "discoveries_collected", "ships_collected", "furthest_expedition", "largest_cargo_haul"}

func (g *game) drawStation(screen *ebiten.Image, r rectangle, p uiPalette) {
	// Compose the station through a reference canvas sized to the panel so
	// text renders at native resolution without intermediate scaling.  This
	// matches drawWorldMap, keeps the station font crisp at every supported
	// viewport, and preserves the ADR-0039 reference-canvas invariant across
	// all panels.
	drawReferenceCanvas(screen, r, rectangle{width: r.width, height: r.height}, &g.stationSurface, func(surface *ebiten.Image, reference rectangle) {
		g.drawStationBase(surface, reference, p)
	})
}

func (g *game) drawStationBase(screen *ebiten.Image, r rectangle, p uiPalette) {
	fillPanel(screen, r, stationWorkspaceFill(p.panel), p.cyanSoft)
	u := min(r.width/1120, r.height/780)
	s := g.settings.TextScale * float64(u)
	docked := g.station != nil && g.station.Docked
	state := "EXPEDITION ACTIVE"
	stateColor := p.cyan
	if docked {
		state = "DOCKED · STATION SERVICES READY"
	}
	headerY := r.y + 18*u
	drawText(screen, g.content.world.StationName, float64(r.x+28*u), float64(headerY), 1.35*s, p.text)
	drawText(screen, state, float64(r.x+28*u), float64(headerY+30*u), .82*s, stateColor)
	if docked {
		close := stationCloseRect(r)
		drawTextRight(screen, fmt.Sprintf("%d CR", g.credits), float64(close.x-18*u), float64(headerY+4*u), .9*s, p.cargo)
	}
	button(screen, stationCloseRect(r), "CLOSE", true, p, .78*s)
	drawUITabs(screen, uiTabs{
		Bounds:   rectangle{x: r.x + 28*u, y: r.y + 74*u, width: r.width - 56*u, height: 34 * u},
		Labels:   stationTabs,
		Selected: g.stationTab,
		Scale:    .86 * s,
		Style:    newUITabsStyle(p),
	})
	vector.StrokeLine(screen, r.x+28*u, r.y+114*u, r.x+r.width-28*u, r.y+114*u, 1, p.cyanSoft, true)
	body := stationBodyRect(r)
	if g.station == nil {
		drawText(screen, "Waiting for authoritative station state…", float64(body.x), float64(body.y), 1.0*s, p.muted)
		return
	}
	switch g.stationTab {
	case 0:
		g.drawStationCargo(screen, body, p)
	case 1:
		g.drawHangar(screen, body, p)
	case 2:
		g.drawStationLog(screen, body, p)
	}
}

func (g *game) drawReturnSummary(screen *ebiten.Image, r rectangle, p uiPalette) {
	drawReferenceCanvas(screen, r, rectangle{width: r.width, height: r.height}, &g.stationSurface, func(surface *ebiten.Image, reference rectangle) {
		fillPanel(surface, reference, stationWorkspaceFill(p.panel), p.amber)
		u := min(reference.width/980, reference.height/690)
		s := g.settings.TextScale * float64(u)
		drawText(surface, "Expedition complete", float64(28*u), float64(28*u), 1.35*s, p.text)
		drawText(surface, "Cargo secured — review manifest below", float64(28*u), float64(58*u), .86*s, p.muted)
		body := returnSummaryBodyRect(reference)
		g.drawExpeditionSummary(surface, body, p)
		canSell := g.station != nil && g.station.Docked && g.cargo != nil && len(g.cargo.Items) > 0 && !g.salePending
		button(surface, returnSummarySellRect(reference), "SELL CARGO", canSell, p, s)
		button(surface, returnSummaryContinueRect(reference), "KEEP FLYING", true, p, s)
		button(surface, returnSummaryEnterRect(reference), "ENTER STATION", g.station != nil && g.station.Docked, p, s)
		if g.salePending {
			drawText(surface, "SALE PENDING…", float64(32*u), float64(reference.height-26*u), .86*s, p.amber)
		}
	})
}

func returnSummaryBodyRect(r rectangle) rectangle {
	u := min(r.width/980, r.height/690)
	return rectangle{x: r.x + 32*u, y: r.y + 92*u, width: r.width - 64*u, height: r.height - 200*u}
}

func returnSummarySellRect(r rectangle) rectangle {
	u := min(r.width/980, r.height/690)
	return rectangle{x: r.x + 32*u, y: r.y + r.height - 82*u, width: 270 * u, height: 48 * u}
}

func returnSummaryContinueRect(r rectangle) rectangle {
	u := min(r.width/980, r.height/690)
	return rectangle{x: r.x + r.width/2 - 100*u, y: r.y + r.height - 82*u, width: 200 * u, height: 48 * u}
}

func returnSummaryEnterRect(r rectangle) rectangle {
	u := min(r.width/980, r.height/690)
	return rectangle{x: r.x + r.width - 302*u, y: r.y + r.height - 82*u, width: 270 * u, height: 48 * u}
}

func stationWorkspaceFill(panel color.RGBA) color.RGBA {
	// The station opens over the docked world and expedition HUD. Treat it as
	// a workspace rather than a translucent HUD card so world labels, missing
	// asset placeholders, and the status panel cannot show through its text.
	panel.A = 255
	return panel
}

func stationCloseRect(r rectangle) rectangle {
	u := min(r.width/1120, r.height/780)
	return rectangle{x: r.x + r.width - 132*u, y: r.y + 16*u, width: 104 * u, height: 34 * u}
}

func stationBodyRect(r rectangle) rectangle {
	u := min(r.width/1120, r.height/780)
	return rectangle{x: r.x + 34*u, y: r.y + 132*u, width: r.width - 68*u, height: r.height - 160*u}
}

func (g *game) drawStationCargo(screen *ebiten.Image, r rectangle, p uiPalette) {
	u := min(r.width/1052, r.height/590)
	s := g.settings.TextScale * float64(u)
	drawText(screen, "Cargo manifest", float64(r.x), float64(r.y), 1.2*s, p.text)
	drawText(screen, "Values are server-authored. Selling converts the complete manifest immediately.", float64(r.x), float64(r.y+34*u), .95*s, p.muted)
	total := uint64(0)
	items := []*spaceminerpb.CargoItem(nil)
	if g.cargo != nil {
		items = append(items, g.cargo.Items...)
	}
	sort.Slice(items, func(i, j int) bool { return items[i].ResourceId < items[j].ResourceId })
	for _, item := range items {
		price := uint32(0)
		if resource, ok := g.resource(item.ResourceId); ok {
			price = resource.CreditValue
		}
		line := uint64(item.Quantity) * uint64(price)
		total += line
	}
	footerY := r.y + r.height - 120*u
	viewport := stationCargoViewport(r, u)
	contentHeight := max(36*u, float32(max(1, len(items)))*34*u+4*u)
	g.cargoScroll.Set(contentHeight, viewport.height)
	drawUIViewport(screen, viewport, g.cargoScroll, newUIViewportStyle(p))
	y := viewport.y + 8*u - g.cargoScroll.Offset()
	if len(items) == 0 {
		row := rectangle{x: viewport.x, y: y, width: viewport.width - 12*u, height: 28 * u}
		if uiRowVisible(row, viewport) {
			drawText(screen, "Cargo hold empty — return with discoveries to sell.", float64(row.x+8*u), float64(row.y+6*u), 1.05*s, p.muted)
		}
	} else {
		for _, item := range items {
			resource, ok := g.resource(item.ResourceId)
			name := "Unknown resource"
			price := uint32(0)
			if ok {
				name, price = resource.Name, resource.CreditValue
			}
			line := uint64(item.Quantity) * uint64(price)
			row := rectangle{x: viewport.x, y: y, width: viewport.width - 12*u, height: 30 * u}
			if uiRowVisible(row, viewport) {
				drawText(screen, elide(fmt.Sprintf("%s  × %d", name, item.Quantity), 46), float64(row.x+8*u), float64(row.y+5*u), 1.05*s, p.text)
				drawTextRight(screen, fmt.Sprintf("%d credits", line), float64(row.x+row.width-8*u), float64(row.y+5*u), 1.05*s, p.amber)
			}
			y += 34 * u
		}
	}
	vector.StrokeLine(screen, r.x, footerY, r.x+r.width, footerY, max(1, u), p.cyanSoft, true)
	drawText(screen, fmt.Sprintf("MANIFEST VALUE  %d CREDITS", total), float64(r.x), float64(r.y+r.height-92*u), 1.15*s, p.text)
	button(screen, stationCargoSellRect(r), "SELL ALL CARGO", g.station.Docked && len(items) > 0, p, s)
	if g.saleResult != nil {
		message := g.saleResult.Reason
		clr := p.amber
		if g.saleResult.Accepted {
			message = fmt.Sprintf("Sale complete · +%d credits · lifetime %d", g.saleResult.CreditsEarned, g.saleResult.LifetimeScore)
			clr = p.cyan
		}
		drawText(screen, elide(message, 72), float64(r.x), float64(r.y+r.height-28*u), .95*s, clr)
	}
}

func (g *game) drawExpeditionSummary(screen *ebiten.Image, r rectangle, p uiPalette) {
	u := min(r.width/1052, r.height/590)
	s := g.settings.TextScale * float64(u)
	drawText(screen, "Expedition return", float64(r.x), float64(r.y), 1.35*s, p.text)
	if g.expeditionSummary == nil {
		drawText(screen, "No completed expedition is available in this session yet.", float64(r.x), float64(r.y+52*u), 1.05*s, p.muted)
		return
	}
	v := g.expeditionSummary
	ship, _ := g.ship(v.ShipId)
	balance, lifetime := v.Credits, v.LifetimeScore
	accountStats, shipStats := v.AccountStatistics, v.ShipStatistics
	progressValues := g.expeditionSummaryAchievements()
	if g.saleResult != nil && g.saleResult.Accepted {
		balance, lifetime = g.saleResult.Credits, g.saleResult.LifetimeScore
		if g.station != nil {
			accountStats = g.station.Statistics
		}
		if owned := g.ownedShip(v.ShipId); owned != nil {
			shipStats = owned.Statistics
		}
	}
	drawText(screen, fmt.Sprintf("EXPEDITION %d  ·  %s", v.ExpeditionNumber, ship.Name), float64(r.x), float64(r.y+48*u), 1.05*s, p.cyan)
	drawText(screen, fmt.Sprintf("Duration %s   Distance %.0f gu   Furthest %.0f gu", (time.Duration(v.DurationMillis)*time.Millisecond).Round(time.Second), v.Distance, v.FurthestPoint), float64(r.x), float64(r.y+86*u), 1.05*s, p.text)
	drawText(screen, fmt.Sprintf("Balance %d credits   Lifetime %d   Returned cargo value %d", balance, lifetime, v.CargoCreditValue), float64(r.x), float64(r.y+124*u), 1.05*s, p.text)
	drawText(screen, fmt.Sprintf("Account · %d expeditions · %.0f gu · largest haul %d CU", accountStats.Expeditions, accountStats.Distance, accountStats.LargestCargoHaul), float64(r.x), float64(r.y+156*u), .95*s, p.muted)
	drawText(screen, fmt.Sprintf("Ship · %d expeditions · %.0f gu · %d CU · largest haul %d CU", shipStats.Expeditions, shipStats.Distance, shipStats.CargoUnits, shipStats.LargestCargoHaul), float64(r.x), float64(r.y+184*u), .95*s, p.muted)
	drawText(screen, "CARGO & DISCOVERIES", float64(r.x), float64(r.y+236*u), .95*s, p.cyan)
	leftViewport := summaryLeftViewport(r, u)
	leftRows := len(v.Cargo) + len(v.NewDiscoveryIds)
	if len(v.Cargo) == 0 {
		leftRows++
	}
	leftRows++ // collection total
	g.summaryScroll.Set(float32(max(1, leftRows))*28*u+12*u, leftViewport.height)
	drawUIViewport(screen, leftViewport, g.summaryScroll, newUIViewportStyle(p))
	y := leftViewport.y + 8*u - g.summaryScroll.Offset()
	if len(v.Cargo) == 0 {
		row := rectangle{x: leftViewport.x, y: y, width: leftViewport.width - 12*u, height: 24 * u}
		if uiRowVisible(row, leftViewport) {
			drawText(screen, "No cargo returned", float64(row.x+8*u), float64(row.y+4*u), s, p.muted)
		}
		y += 28 * u
	} else {
		for _, item := range v.Cargo {
			resource, _ := g.resource(item.ResourceId)
			row := rectangle{x: leftViewport.x, y: y, width: leftViewport.width - 12*u, height: 24 * u}
			if uiRowVisible(row, leftViewport) {
				drawText(screen, elide(fmt.Sprintf("%s × %d", resource.Name, item.Quantity), 34), float64(row.x+8*u), float64(row.y+4*u), s, p.text)
			}
			y += 28 * u
		}
	}
	for _, id := range v.NewDiscoveryIds {
		resource, _ := g.resource(id)
		row := rectangle{x: leftViewport.x, y: y, width: leftViewport.width - 12*u, height: 24 * u}
		if uiRowVisible(row, leftViewport) {
			drawText(screen, elide("NEW DISCOVERY · "+resource.Name, 34), float64(row.x+8*u), float64(row.y+4*u), s, p.amber)
		}
		y += 28 * u
	}
	if uiRowVisible(rectangle{x: leftViewport.x, y: y, width: leftViewport.width - 12*u, height: 24 * u}, leftViewport) {
		drawText(screen, fmt.Sprintf("Collection %d discovered", len(v.DiscoveryIds)), float64(leftViewport.x+8*u), float64(y+4*u), .92*s, p.muted)
	}
	x := r.x + r.width*.54
	drawText(screen, "ACHIEVEMENT PROGRESS  ·  SCROLL", float64(x), float64(r.y+236*u), .95*s, p.cyan)
	achievementViewport := summaryAchievementViewport(r, u)
	rowStep := summaryAchievementRowStep(u)
	g.achievementScroll.Set(summaryAchievementContentHeight(len(progressValues), u), achievementViewport.height)
	drawUIViewport(screen, achievementViewport, g.achievementScroll, newUIViewportStyle(p))
	ay := achievementViewport.y + 8*u - g.achievementScroll.Offset()
	if len(progressValues) == 0 {
		drawText(screen, "No achievement progress recorded", float64(achievementViewport.x+8*u), float64(ay+4*u), .9*s, p.muted)
	} else {
		for _, progress := range progressValues {
			row := rectangle{x: achievementViewport.x, y: ay, width: achievementViewport.width - 12*u, height: rowStep}
			if !uiRowVisible(row, achievementViewport) {
				ay += rowStep
				continue
			}
			definition, _ := g.achievement(progress.AchievementId)
			state := fmt.Sprintf("%d / %d", progress.Current, progress.Threshold)
			if progress.Earned {
				state = "EARNED"
			}
			drawText(screen, elide(definition.Name+"  ·  "+state, 48), float64(achievementViewport.x+8*u), float64(ay+4*u), s, p.text)
			ay += rowStep
		}
	}
	if g.saleResult != nil && g.saleResult.Accepted {
		drawText(screen, fmt.Sprintf("SALE  +%d credits   BALANCE %d   LIFETIME %d", g.saleResult.CreditsEarned, g.saleResult.Credits, g.saleResult.LifetimeScore), float64(achievementViewport.x), float64(r.y+r.height-38*u), .82*s, p.cyan)
	}
	if g.summaryScroll.NeedsScroll() || g.achievementScroll.NeedsScroll() {
		drawText(screen, "WHEEL / PAGE UP · PAGE DOWN TO SCROLL", float64(r.x), float64(r.y+r.height-34*u), .72*s, p.muted)
	}
	drawText(screen, "Reopening this record is read-only; rewards are applied only by authoritative sale/progression operations.", float64(r.x), float64(r.y+r.height-14*u), .78*s, p.muted)
}

func (g *game) drawHangar(screen *ebiten.Image, r rectangle, p uiPalette) {
	u := min(r.width/1052, r.height/590)
	s := g.settings.TextScale * float64(u)
	ships := append([]session.ShipDefinition(nil), g.content.ships...)
	sort.Slice(ships, func(i, j int) bool { return ships[i].Name < ships[j].Name })
	if len(ships) == 0 {
		drawText(screen, "No public ship definitions available.", float64(r.x), float64(r.y), s, p.muted)
		return
	}
	if g.stationShipCursorID == "" {
		g.syncStationShipIndex()
	}
	if g.stationShipIndex >= len(ships) {
		g.stationShipIndex = 0
	}
	selected := ships[g.stationShipIndex]
	drawText(screen, "Hangar", float64(r.x), float64(r.y), 1.2*s, p.text)
	listWidth := 280 * u
	for i, ship := range ships {
		owned := g.ownedShip(ship.ID)
		marker := "LOCKED"
		if owned != nil && owned.Usable {
			marker = "OWNED"
		}
		if ship.ID == g.station.SelectedShipId {
			marker = "SELECTED"
		}
		clr := p.muted
		if i == g.stationShipIndex {
			clr = p.text
		}
		drawText(screen, fmt.Sprintf("%s  ·  %s", elide(ship.Name, 22), marker), float64(r.x), float64(r.y+(54+float32(i)*36)*u), s, clr)
	}
	x := r.x + listWidth + 32*u
	vector.StrokeLine(screen, x-18*u, r.y, x-18*u, r.y+r.height, max(1, u), p.cyanSoft, true)
	drawText(screen, selected.Name, float64(x), float64(r.y), 1.35*s, p.text)
	drawText(screen, elide(selected.Role+" · "+selected.Description, 62), float64(x), float64(r.y+36*u), .95*s, p.muted)
	g.drawShipPresentationIcon(screen, presentation.Point{X: r.x + r.width - 82*u, Y: r.y + 104*u}, 112*u, selected, p.cyan, p)
	stats := []string{fmt.Sprintf("Speed %.0f GU/s", selected.Speed), fmt.Sprintf("Cargo %d CU", selected.CargoCapacity), fmt.Sprintf("Hull %.0f", selected.MaxHull), fmt.Sprintf("Battery %.0f  ·  regen %.1f/s", selected.BatteryCapacity, selected.EnergyRegeneration), fmt.Sprintf("Mining %.1f/s  ·  range %.0f GU  ·  drill %.1f", selected.MiningSpeed, selected.MiningRange, selected.DrillStrength), fmt.Sprintf("Radiation resistance %.1f", selected.RadiationResistance)}
	for i, line := range stats {
		drawText(screen, line, float64(x), float64(r.y+(130+float32(i)*30)*u), s, p.text)
	}
	owned := g.ownedShip(selected.ID)
	insurance := "Not owned"
	if owned != nil {
		if selected.InsuranceMode == "never" {
			insurance = "Never insurable"
		} else if owned.Insured {
			insurance = "Insured"
		} else {
			insurance = "Not insured"
		}
	}
	insurancePrice := gamecontent.InsuranceCost(contentShip(selected))
	drawText(screen, fmt.Sprintf("INSURANCE  %s  ·  %d credits when eligible", insurance, insurancePrice), float64(x), float64(r.y+330*u), s, p.cyan)
	if owned != nil {
		drawText(screen, fmt.Sprintf("Personal · %d expeditions · %.0f gu · %d CU · %d credits", owned.Statistics.Expeditions, owned.Statistics.Distance, owned.Statistics.CargoUnits, owned.Statistics.CreditsEarned), float64(x), float64(r.y+370*u), .95*s, p.text)
	}
	requirement := "No achievement required"
	if selected.RequiredAchievementID != "" {
		requirement = "Requires " + selected.RequiredAchievementID
	}
	drawText(screen, fmt.Sprintf("%s  ·  PRICE %d CREDITS", requirement, selected.CreditCost), float64(x), float64(r.y+420*u), .95*s, p.muted)
	action, enabled, _ := g.hangarAction(selected)
	if action == "SELECTED" {
		selectedButton(screen, stationHangarActionRect(r), action, p, s)
	} else {
		button(screen, stationHangarActionRect(r), action, enabled, p, s)
	}
	insuranceAction, insuranceEnabled := g.insuranceAction(selected, insurancePrice)
	button(screen, stationHangarInsuranceRect(r), insuranceAction, insuranceEnabled, p, s)
	if g.insuranceResult != nil {
		drawResult(screen, r.y+r.height-52, g.insuranceResult.Accepted, g.insuranceResult.Reason, "Insurance purchased", r.x, p, s)
	}
	if g.purchaseResult != nil {
		drawResult(screen, r.y+r.height-28, g.purchaseResult.Accepted, g.purchaseResult.Reason, "Purchase complete", r.x, p, s)
	}
	if g.selectionResult != nil {
		drawResult(screen, r.y+r.height-28, g.selectionResult.Accepted, g.selectionResult.Reason, "Ship selected", r.x, p, s)
	}
}

func (g *game) drawJournal(screen *ebiten.Image, r rectangle, p uiPalette) {
	u := min(r.width/1052, r.height/590)
	s := g.settings.TextScale * float64(u)
	drawText(screen, "Journey", float64(r.x), float64(r.y), 1.2*s, p.text)
	drawText(screen, fmt.Sprintf("Lifetime score %d  ·  Credits %d  ·  Furthest %.0f gu", g.station.LifetimeScore, g.station.Credits, g.station.Statistics.FurthestPoint), float64(r.x), float64(r.y+44*u), 1.05*s, p.text)
	drawText(screen, "COLLECTION", float64(r.x), float64(r.y+100*u), .95*s, p.cyan)
	unknown := max(0, len(g.content.resources)-len(g.station.DiscoveryIds))
	collection := collectionViewport(r, u)
	collectionHeight := float32(len(g.station.DiscoveryIds)) * 28 * u
	if unknown > 0 {
		collectionHeight += 28 * u
	}
	g.collectionScroll.Set(max(36*u, collectionHeight+12*u), collection.height)
	drawUIViewport(screen, collection, g.collectionScroll, newUIViewportStyle(p))
	y := collection.y + 8*u - g.collectionScroll.Offset()
	for _, id := range g.station.DiscoveryIds {
		resource, ok := g.resource(id)
		name := id
		if ok {
			name = resource.Name
		}
		row := rectangle{x: collection.x, y: y, width: collection.width - 12*u, height: 24 * u}
		if uiRowVisible(row, collection) {
			drawText(screen, elide(name, 34), float64(row.x+8*u), float64(row.y+4*u), s, p.text)
		}
		y += 28 * u
	}
	if unknown > 0 && uiRowVisible(rectangle{x: collection.x, y: y, width: collection.width - 12*u, height: 24 * u}, collection) {
		drawText(screen, fmt.Sprintf("UNDISCOVERED · %d entries", unknown), float64(collection.x+8*u), float64(y+4*u), s, p.muted)
	}
	x := r.x + r.width*.52
	drawText(screen, "ACHIEVEMENTS & TITLES", float64(x), float64(r.y+100*u), .95*s, p.cyan)
	viewport := journalViewport(r, u)
	contentHeight := g.journalContentHeight(u)
	g.journalScroll.Set(contentHeight, viewport.height)
	drawUIViewport(screen, viewport, g.journalScroll, newUIViewportStyle(p))
	contentY := viewport.y - g.journalScroll.Offset()
	contentWidth := viewport.width - 12
	rowHeight := 46 * u
	for _, progress := range g.station.AchievementProgress {
		row := rectangle{x: viewport.x, y: contentY, width: contentWidth, height: rowHeight - 5*u}
		if journalRowVisible(row, viewport) {
			drawUIListRow(screen, row, false, newUIListRowStyle(p, 130))
			def, _ := g.achievement(progress.AchievementId)
			state := fmt.Sprintf("%d / %d", progress.Current, progress.Threshold)
			stateColor := p.muted
			if progress.Earned {
				state, stateColor = "EARNED", p.cyan
			}
			drawUITextInRect(screen, def.Name, rectangle{x: row.x + 12*u, y: row.y + 3*u, width: row.width - 24*u, height: 17 * u}, .88*s, p.text, uiAlignStart, uiAlignCenter)
			drawUITextInRect(screen, state, rectangle{x: row.x + 12*u, y: row.y + 20*u, width: row.width*.42 - 12*u, height: 17 * u}, .68*s, stateColor, uiAlignStart, uiAlignCenter)
			if def.Title != "" {
				drawUITextInRect(screen, "TITLE · "+def.Title, rectangle{x: row.x + row.width*.42, y: row.y + 20*u, width: row.width*.58 - 12*u, height: 17 * u}, .68*s, p.amber, uiAlignEnd, uiAlignCenter)
			}
		}
		contentY += rowHeight
	}
	if len(g.station.AchievementProgress) == 0 {
		row := rectangle{x: viewport.x, y: contentY, width: contentWidth, height: 32 * u}
		if journalRowVisible(row, viewport) {
			drawText(screen, "No achievements recorded yet.", float64(viewport.x+12*u), float64(contentY+8*u), .82*s, p.muted)
		}
		contentY += 40 * u
	}
	contentY += 10 * u
	if journalRowVisible(rectangle{x: viewport.x, y: contentY, width: contentWidth, height: 26 * u}, viewport) {
		drawText(screen, "TITLES  ·  CLICK A ROW TO EQUIP", float64(viewport.x+4*u), float64(contentY+4*u), .74*s, p.amber)
	}
	contentY += 30 * u
	if len(g.station.Titles) == 0 {
		row := rectangle{x: viewport.x, y: contentY, width: contentWidth, height: 32 * u}
		if journalRowVisible(row, viewport) {
			drawText(screen, "Earn an achievement to unlock a title.", float64(viewport.x+12*u), float64(contentY+8*u), .82*s, p.muted)
		}
		contentY += 38 * u
	} else {
		for _, title := range g.station.Titles {
			row := rectangle{x: viewport.x, y: contentY, width: contentWidth, height: 39 * u}
			if journalRowVisible(row, viewport) {
				selected := title == g.station.SelectedTitle
				drawUIListRow(screen, row, selected, newUIListRowStyle(p, 160))
				accent := p.amber
				label := "EQUIP"
				if selected {
					accent, label = p.cyan, "EQUIPPED"
				}
				buttonBounds := rectangle{x: row.x + row.width - 104*u, y: row.y + 5*u, width: 92 * u, height: 28 * u}
				drawUITextInRect(screen, "TITLE · "+title, rectangle{x: row.x + 12*u, y: row.y + 6*u, width: buttonBounds.x - row.x - 26*u, height: 27 * u}, .82*s, accent, uiAlignStart, uiAlignCenter)
				if selected {
					selectedButton(screen, buttonBounds, label, p, .64*s)
				} else {
					button(screen, buttonBounds, label, g.station.Docked, p, .64*s)
				}
			}
			contentY += 44 * u
		}
	}
	contentY += 12 * u
	if journalRowVisible(rectangle{x: viewport.x, y: contentY, width: contentWidth, height: 26 * u}, viewport) {
		drawText(screen, "RECENT PROGRESS", float64(viewport.x+4*u), float64(contentY+4*u), .74*s, p.cyan)
	}
	contentY += 29 * u
	if len(g.recentNotifications) == 0 {
		row := rectangle{x: viewport.x, y: contentY, width: contentWidth, height: 28 * u}
		if journalRowVisible(row, viewport) {
			drawText(screen, "Awards received this session will stay here.", float64(viewport.x+12*u), float64(contentY+8*u), .82*s, p.muted)
		}
	} else {
		for i := len(g.recentNotifications) - 1; i >= 0; i-- {
			n := g.recentNotifications[i]
			row := rectangle{x: viewport.x, y: contentY, width: contentWidth, height: 29 * u}
			if journalRowVisible(row, viewport) {
				drawText(screen, elide(string(n.Kind)+"  ·  "+n.Message, 44), float64(row.x+12*u), float64(row.y+7*u), .72*s, p.text)
				drawTextRight(screen, n.At.Format("15:04"), float64(row.x+row.width-12*u), float64(row.y+7*u), .64*s, p.muted)
			}
			contentY += 32 * u
		}
	}
	if g.titleSelectionResult != nil {
		message, accent := g.titleSelectionResult.Reason, p.amber
		if g.titleSelectionResult.Accepted {
			message, accent = "TITLE EQUIPPED  ·  "+g.titleSelectionResult.Title, p.cyan
		}
		drawText(screen, elide(message, 56), float64(x), float64(r.y+r.height-10*u), .72*s, accent)
	} else if g.journalScroll.NeedsScroll() || g.collectionScroll.NeedsScroll() {
		drawText(screen, "WHEEL / PAGE UP · PAGE DOWN TO SCROLL", float64(x), float64(r.y+r.height-10*u), .62*s, p.muted)
	}
}

func journalViewport(r rectangle, u float32) rectangle {
	return rectangle{x: r.x + r.width*.52, y: r.y + 132*u, width: r.width * .48, height: max(48*u, r.height-168*u)}
}

func collectionViewport(r rectangle, u float32) rectangle {
	return rectangle{x: r.x, y: r.y + 132*u, width: r.width * .48, height: max(48*u, r.height-168*u)}
}

func stationCargoViewport(r rectangle, u float32) rectangle {
	footerY := r.y + r.height - 120*u
	return rectangle{x: r.x, y: r.y + 82*u, width: r.width, height: max(48*u, footerY-r.y-92*u)}
}

func summaryLeftViewport(r rectangle, u float32) rectangle {
	return rectangle{x: r.x, y: r.y + 264*u, width: r.width * .48, height: max(48*u, r.height-316*u)}
}

func summaryAchievementViewport(r rectangle, u float32) rectangle {
	return rectangle{x: r.x + r.width*.52, y: r.y + 264*u, width: r.width * .48, height: max(48*u, r.height-316*u)}
}

func summaryScrollViewport(r rectangle) rectangle {
	body := returnSummaryBodyRect(r)
	u := min(body.width/1052, body.height/590)
	return summaryLeftViewport(body, u)
}

func summaryAchievementScrollViewport(r rectangle) rectangle {
	body := returnSummaryBodyRect(r)
	u := min(body.width/1052, body.height/590)
	return summaryAchievementViewport(body, u)
}

func summaryAchievementRowStep(u float32) float32 {
	return 30 * u
}

func summaryAchievementContentHeight(count int, u float32) float32 {
	return 16*u + float32(max(1, count))*summaryAchievementRowStep(u)
}

func journalRowVisible(row, viewport rectangle) bool {
	return uiRowVisible(row, viewport)
}

func uiRowVisible(row, viewport rectangle) bool {
	return row.y >= viewport.y && row.y+row.height <= viewport.y+viewport.height
}

func (g *game) journalContentHeight(u float32) float32 {
	height := float32(len(g.station.AchievementProgress)) * 46 * u
	if len(g.station.AchievementProgress) == 0 {
		height += 40 * u
	}
	height += 10*u + 30*u
	if len(g.station.Titles) == 0 {
		height += 38 * u
	} else {
		height += float32(len(g.station.Titles)) * 44 * u
	}
	height += 12*u + 29*u
	if len(g.recentNotifications) == 0 {
		height += 32 * u
	} else {
		height += float32(len(g.recentNotifications)) * 32 * u
	}
	return height + 12*u
}

func (g *game) refreshStationScrollState(r rectangle) {
	if g.station == nil {
		return
	}
	body := stationBodyRect(r)
	u := min(body.width/1052, body.height/590)
	items := 0
	if g.cargo != nil {
		items = len(g.cargo.Items)
	}
	cargoViewport := stationCargoViewport(body, u)
	g.cargoScroll.Set(max(36*u, float32(max(1, items))*34*u+4*u), cargoViewport.height)
	collection := collectionViewport(body, u)
	unknown := max(0, len(g.content.resources)-len(g.station.DiscoveryIds))
	collectionHeight := float32(len(g.station.DiscoveryIds)) * 28 * u
	if unknown > 0 {
		collectionHeight += 28 * u
	}
	g.collectionScroll.Set(max(36*u, collectionHeight+12*u), collection.height)
	journal := stationLogJournalRect(body)
	ju := min(journal.width/1052, journal.height/590)
	journalView := journalViewport(journal, ju)
	g.journalScroll.Set(g.journalContentHeight(ju), journalView.height)
}

func (g *game) refreshSummaryScrollState(r rectangle) {
	if g.expeditionSummary == nil {
		return
	}
	body := returnSummaryBodyRect(r)
	u := min(body.width/1052, body.height/590)
	viewport := summaryScrollViewport(r)
	v := g.expeditionSummary
	rows := len(v.Cargo) + len(v.NewDiscoveryIds) + 1
	if len(v.Cargo) == 0 {
		rows++
	}
	g.summaryScroll.Set(float32(max(1, rows))*28*u+12*u, viewport.height)
	g.achievementScroll.Set(summaryAchievementContentHeight(len(g.expeditionSummaryAchievements()), u), summaryAchievementScrollViewport(r).height)
}

func (g *game) expeditionSummaryAchievements() []*spaceminerpb.AchievementProgress {
	if g.expeditionSummary == nil {
		return nil
	}
	if g.saleResult != nil && g.saleResult.Accepted && g.station != nil {
		return g.station.AchievementProgress
	}
	return g.expeditionSummary.AchievementProgress
}

func (g *game) summaryScrollAt(r rectangle, x, y float32) *scrollState {
	if summaryScrollViewport(r).contains(x, y) {
		return &g.summaryScroll
	}
	if summaryAchievementScrollViewport(r).contains(x, y) {
		return &g.achievementScroll
	}
	return nil
}

func (g *game) stationScrollAt(r rectangle, x, y float32) *scrollState {
	if g.station == nil {
		return nil
	}
	body := stationBodyRect(r)
	u := min(body.width/1052, body.height/590)
	point := func(viewport rectangle, state *scrollState) *scrollState {
		if viewport.contains(x, y) {
			return state
		}
		return nil
	}
	switch g.stationTab {
	case 0:
		return point(stationCargoViewport(body, u), &g.cargoScroll)
	case 2:
		journal := stationLogJournalRect(body)
		ju := min(journal.width/1052, journal.height/590)
		if state := point(collectionViewport(journal, ju), &g.collectionScroll); state != nil {
			return state
		}
		return point(journalViewport(journal, ju), &g.journalScroll)
	default:
		return nil
	}
}

func (g *game) drawStationLog(screen *ebiten.Image, r rectangle, p uiPalette) {
	journal := stationLogJournalRect(r)
	g.drawJournal(screen, journal, p)
	g.drawLeaderboard(screen, stationLogRanksRect(r), p)
}

// stationLogJournalRect is the journal area inside the LOG tab body: the body
// minus the bottom leaderboard ranks band. drawJournal recomputes its scale
// from this rect, so every scroll hit-test must use the same rect and scale.
func stationLogJournalRect(body rectangle) rectangle {
	u := min(body.width/1052, body.height/590)
	ranksH := min(118*u, body.height*.34)
	return rectangle{x: body.x, y: body.y, width: body.width, height: body.height - ranksH - 8*u}
}

func stationLogRanksRect(body rectangle) rectangle {
	u := min(body.width/1052, body.height/590)
	ranksH := min(118*u, body.height*.34)
	return rectangle{x: body.x, y: body.y + body.height - ranksH, width: body.width, height: ranksH}
}

// leaderboardCategoryY is the shared baseline for the category selector row.
// drawLeaderboard draws it and handleStationClick hit-tests it, so both must
// derive it from the same rect and scale or clicks miss the category labels.
func leaderboardCategoryY(r rectangle, u float32) float32 {
	return r.y + min(36*u, r.height*.28)
}

func (g *game) drawLeaderboard(screen *ebiten.Image, r rectangle, p uiPalette) {
	u := min(r.width/1052, r.height/590)
	s := g.settings.TextScale * float64(u)
	drawText(screen, "Nearby ranks", float64(r.x), float64(r.y), 1.0*s, p.text)
	categoryWidth := r.width / float32(len(leaderboardCategories))
	categoryY := leaderboardCategoryY(r, u)
	for i, category := range leaderboardCategories {
		clr := p.muted
		if category == g.leaderboardCategory {
			clr = p.text
		}
		drawText(screen, strings.ReplaceAll(category, "_", " "), float64(r.x+float32(i)*categoryWidth), float64(categoryY), .74*s, clr)
	}
	y := categoryY + 28*u
	if g.leaderboard == nil {
		drawText(screen, "Choose a category to load stable nearby ranks.", float64(r.x), float64(y), s, p.muted)
		return
	}
	for _, rank := range g.leaderboard.Ranks {
		marker := " "
		clr := p.text
		if rank.IsRequester {
			marker = "YOU"
			clr = p.cyan
		}
		drawText(screen, fmt.Sprintf("#%-4d  %-24s  %10.0f  %s", rank.Rank, rank.DisplayName, rank.Value, marker), float64(r.x), float64(y), 1.05*s, clr)
		y += 38 * u
	}
	drawText(screen, "Ranks are server-sorted with stable account-ID tie breaks.", float64(r.x), float64(r.y+r.height-34), .9*s, p.muted)
}

func (g *game) drawProfile(screen *ebiten.Image, r rectangle, p uiPalette) {
	u := min(r.width/1052, r.height/590)
	s := g.settings.TextScale * float64(u)
	drawText(screen, "Player profile", float64(r.x), float64(r.y), 1.2*s, p.text)
	if g.profile == nil {
		drawText(screen, "Select a player ship or chat identity to view their public profile.", float64(r.x), float64(r.y+52*u), s, p.muted)
		return
	}
	v := g.profile
	ship, _ := g.ship(v.CurrentShipId)
	title := v.Title
	if title == "" {
		title = "No title selected"
	}
	drawText(screen, elide(v.DisplayName, 42), float64(r.x), float64(r.y+58*u), 1.45*s, p.text)
	drawText(screen, title, float64(r.x), float64(r.y+98*u), 1.0*s, p.amber)
	drawText(screen, "CURRENT SHIP  "+ship.Name, float64(r.x), float64(r.y+160*u), 1.05*s, p.cyan)
	g.drawShipPresentationIcon(screen, presentation.Point{X: r.x + 55*u, Y: r.y + 210*u}, 80*u, ship, p.cyan, p)
	lines := []string{fmt.Sprintf("Lifetime score  %d", v.LifetimeScore), fmt.Sprintf("Ships collected  %d", v.ShipsCollected), fmt.Sprintf("Discoveries collected  %d", v.DiscoveriesCollected), fmt.Sprintf("Furthest expedition  %.0f gu", v.FurthestExpedition), fmt.Sprintf("Largest haul  %d CU", v.LargestCargoHaul)}
	for i, line := range lines {
		drawText(screen, line, float64(r.x+r.width*.52), float64(r.y+(78+float32(i)*40)*u), 1.05*s, p.text)
	}
	latest := g.achievementLabel(v.LatestAchievementId)
	if latest == "" {
		latest = "No featured achievement"
	}
	drawText(screen, "Featured achievement  ·  "+latest, float64(r.x), float64(r.y+300*u), s, p.text)
	drawText(screen, "Only permanent public accomplishments are shown.", float64(r.x), float64(r.y+r.height-34), .9*s, p.muted)
}

func (g *game) drawProfileOverlay(screen *ebiten.Image, r rectangle, p uiPalette) {
	// Render at the target's native pixel size. The former 600x460 raster was
	// scaled after text rendering, which made the profile font visibly jagged or
	// soft at every non-1x layout scale.
	drawReferenceCanvas(screen, r, rectangle{width: r.width, height: r.height}, &g.profileSurface, func(surface *ebiten.Image, reference rectangle) {
		g.drawProfileOverlayBase(surface, reference, p)
	})
}

func (g *game) drawProfileOverlayBase(screen *ebiten.Image, r rectangle, p uiPalette) {
	k := min(r.width/profileReferenceWidth, r.height/profileReferenceHeight)
	s := g.settings.TextScale * float64(k)
	fillPanel(screen, r, p.panel, p.cyanSoft)
	drawText(screen, "PUBLIC PROFILE", float64(r.x+22*k), float64(r.y+18*k), s, p.cyan)
	button(screen, profileCloseRect(r), "CLOSE", true, p, s)
	if g.profile == nil {
		drawText(screen, "Select a player to view their public profile.", float64(r.x+22*k), float64(r.y+82*k), s, p.muted)
		return
	}
	v := g.profile
	ship, _ := g.ship(v.CurrentShipId)
	title := v.Title
	if title == "" {
		title = "No title selected"
	}
	drawText(screen, elide(v.DisplayName, 34), float64(r.x+22*k), float64(r.y+70*k), 1.4*s, p.text)
	drawText(screen, title, float64(r.x+22*k), float64(r.y+112*k), s, p.amber)
	drawText(screen, "CURRENT SHIP", float64(r.x+22*k), float64(r.y+164*k), .95*s, p.cyan)
	g.drawShipPresentationIcon(screen, presentation.Point{X: r.x + 78*k, Y: r.y + 236*k}, 92*k, ship, p.cyan, p)
	drawText(screen, elide(ship.Name, 24), float64(r.x+22*k), float64(r.y+296*k), 1.08*s, p.text)
	statsX := r.x + 300*k
	lines := []string{fmt.Sprintf("Lifetime score  %d", v.LifetimeScore), fmt.Sprintf("Ships collected  %d", v.ShipsCollected), fmt.Sprintf("Discoveries  %d", v.DiscoveriesCollected), fmt.Sprintf("Furthest expedition  %.0f gu", v.FurthestExpedition), fmt.Sprintf("Largest haul  %d CU", v.LargestCargoHaul)}
	for i, line := range lines {
		drawText(screen, line, float64(statsX), float64(r.y+(164+float32(i)*34)*k), s, p.text)
	}
	latest := g.achievementLabel(v.LatestAchievementId)
	if latest == "" {
		latest = "No featured achievement"
	}
	drawText(screen, elide("Featured achievement  ·  "+latest, 55), float64(r.x+22*k), float64(r.y+356*k), s, p.text)
	drawText(screen, "Only permanent public accomplishments are shown.", float64(r.x+22*k), float64(r.y+414*k), .86*s, p.muted)
}

func (g *game) handleStationClick(x, y float32, l interfaceLayout) error {
	r := l.Station
	if !r.contains(x, y) {
		g.stationOpen = false
		return nil
	}
	if stationCloseRect(r).contains(x, y) {
		g.stationOpen = false
		return nil
	}
	u := min(r.width/1120, r.height/780)
	tabs := uiTabs{
		Bounds: rectangle{x: r.x + 28*u, y: r.y + 74*u, width: r.width - 56*u, height: 34 * u},
		Labels: stationTabs,
	}
	for index, tab := range tabs.Rects() {
		if tab.contains(x, y) {
			g.stationTab = index
			if index == 2 && g.session != nil {
				return g.session.GetLeaderboard(context.Background(), g.leaderboardCategory, "", 2)
			}
			return nil
		}
	}
	body := stationBodyRect(r)
	if g.stationTab == 0 && stationCargoSellRect(body).contains(x, y) && g.station.Docked && g.cargo != nil && len(g.cargo.Items) > 0 {
		g.saleResult = nil
		return g.session.SellCargo(context.Background())
	}
	if g.stationTab == 1 {
		bodyScale := min(body.width/1052, body.height/590)
		ships := append([]session.ShipDefinition(nil), g.content.ships...)
		sort.Slice(ships, func(i, j int) bool { return ships[i].Name < ships[j].Name })
		if x < body.x+280*bodyScale && y >= body.y+40*bodyScale {
			index := int((y - (body.y + 54*bodyScale)) / (36 * bodyScale))
			if index >= 0 && index < len(ships) {
				g.stationShipIndex = index
				g.stationShipCursorID = ships[index].ID
				return nil
			}
		}
		if stationHangarInsuranceRect(body).contains(x, y) && len(ships) > 0 {
			if g.stationShipIndex >= len(ships) {
				g.stationShipIndex = 0
			}
			ship := ships[g.stationShipIndex]
			_, enabled := g.insuranceAction(ship, gamecontent.InsuranceCost(contentShip(ship)))
			if enabled && g.session != nil {
				g.insuranceResult = nil
				return g.session.BuyInsurance(context.Background(), ship.ID)
			}
			return nil
		}
		if stationHangarActionRect(body).contains(x, y) && len(ships) > 0 {
			if g.stationShipIndex >= len(ships) {
				g.stationShipIndex = 0
			}
			ship := ships[g.stationShipIndex]
			_, enabled, purchase := g.hangarAction(ship)
			if !enabled {
				return nil
			}
			if !purchase {
				g.purchaseResult = nil
				g.selectionResult = nil
				return g.session.SelectShip(context.Background(), ship.ID)
			}
			g.selectionResult = nil
			g.purchaseResult = nil
			return g.session.PurchaseShip(context.Background(), ship.ID)
		}
	}
	if g.stationTab == 2 {
		ranks := stationLogRanksRect(body)
		ru := min(ranks.width/1052, ranks.height/590)
		categoryY := leaderboardCategoryY(ranks, ru)
		if y >= categoryY && y <= categoryY+28*ru {
			categoryWidth := ranks.width / float32(len(leaderboardCategories))
			index := int((x - ranks.x) / categoryWidth)
			if index >= 0 && index < len(leaderboardCategories) {
				g.leaderboardCategory = leaderboardCategories[index]
				g.leaderboard = nil
				if g.session == nil {
					return nil
				}
				return g.session.GetLeaderboard(context.Background(), g.leaderboardCategory, "", 2)
			}
		}
		if title, ok := g.journalTitleAt(stationLogJournalRect(body), x, y); ok && title != g.station.SelectedTitle && g.station.Docked && g.session != nil {
			g.titleSelectionResult = nil
			return g.session.EquipTitle(context.Background(), title)
		}
		return nil
	}
	return nil
}

func (g *game) journalTitleAt(r rectangle, x, y float32) (string, bool) {
	if g.station == nil {
		return "", false
	}
	u := min(r.width/1052, r.height/590)
	viewport := journalViewport(r, u)
	g.journalScroll.Set(g.journalContentHeight(u), viewport.height)
	contentY := viewport.y - g.journalScroll.Offset()
	contentY += float32(len(g.station.AchievementProgress)) * 46 * u
	if len(g.station.AchievementProgress) == 0 {
		contentY += 40 * u
	}
	contentY += 10*u + 30*u
	for _, title := range g.station.Titles {
		row := rectangle{x: viewport.x, y: contentY, width: viewport.width - 12, height: 39 * u}
		if journalRowVisible(row, viewport) && row.contains(x, y) {
			return title, true
		}
		contentY += 44 * u
	}
	return "", false
}

func (g *game) hangarAction(ship session.ShipDefinition) (label string, enabled, purchase bool) {
	if g.station == nil {
		return "UNAVAILABLE", false, false
	}
	owned := g.ownedShip(ship.ID)
	if owned != nil && owned.Usable {
		if ship.ID == g.station.SelectedShipId {
			return "SELECTED", false, false
		}
		return "SELECT SHIP", g.station.Docked, false
	}
	unlocked := ship.RequiredAchievementID == "" || contains(g.station.AchievementIds, ship.RequiredAchievementID)
	return "PURCHASE SHIP", g.station.Docked && unlocked && g.station.Credits >= ship.CreditCost, true
}

func (g *game) insuranceAction(ship session.ShipDefinition, cost uint64) (string, bool) {
	if g.station == nil {
		return "INSURANCE UNAVAILABLE", false
	}
	owned := g.ownedShip(ship.ID)
	if owned == nil || ship.InsuranceMode == "never" {
		return "INSURANCE UNAVAILABLE", false
	}
	if ship.InsuranceMode == "unlimited" || owned.Insured {
		return "INSURANCE INCLUDED", false
	}
	if !g.station.Docked || cost == 0 || g.station.Credits < cost {
		return fmt.Sprintf("BUY INSURANCE · %d CREDITS", cost), false
	}
	return fmt.Sprintf("BUY INSURANCE · %d CREDITS", cost), true
}

func contentShip(ship session.ShipDefinition) gamecontent.Ship {
	return gamecontent.Ship{CreditCost: ship.CreditCost, InsurancePricePercent: ship.InsurancePricePercent}
}

func stationCargoSellRect(r rectangle) rectangle {
	u := min(r.width/1052, r.height/590)
	return rectangle{x: r.x + r.width - 230*u, y: r.y + r.height - 108*u, width: 230 * u, height: 42 * u}
}
func stationHangarActionRect(r rectangle) rectangle {
	u := min(r.width/1052, r.height/590)
	return rectangle{x: r.x + r.width - 250*u, y: r.y + r.height - 78*u, width: 250 * u, height: 42 * u}
}
func stationHangarInsuranceRect(r rectangle) rectangle {
	u := min(r.width/1052, r.height/590)
	return rectangle{x: r.x + r.width - 250*u, y: r.y + r.height - 128*u, width: 250 * u, height: 42 * u}
}
func drawResult(screen *ebiten.Image, y float32, accepted bool, reason, success string, x float32, p uiPalette, s float64) {
	message := reason
	clr := p.amber
	if accepted {
		message = success
		clr = p.cyan
	}
	if message != "" {
		drawText(screen, message, float64(x), float64(y), .95*s, clr)
	}
}
func contains(values []string, want string) bool {
	for _, v := range values {
		if v == want {
			return true
		}
	}
	return false
}
func elide(value string, limit int) string {
	runes := []rune(value)
	if limit < 2 || len(runes) <= limit {
		return value
	}
	return string(runes[:limit-1]) + "…"
}
func (g *game) resource(id string) (session.ResourceDefinition, bool) {
	for _, v := range g.content.resources {
		if v.ID == id {
			return v, true
		}
	}
	return session.ResourceDefinition{}, false
}
func (g *game) ship(id string) (session.ShipDefinition, bool) {
	for _, v := range g.content.ships {
		if v.ID == id {
			return v, true
		}
	}
	return session.ShipDefinition{ID: id, Name: "Unknown ship", Visual: "missing"}, false
}
func (g *game) achievement(id string) (session.AchievementDefinition, bool) {
	for _, v := range g.content.achievements {
		if v.ID == id {
			return v, true
		}
	}
	return session.AchievementDefinition{ID: id, Name: id}, false
}
func (g *game) ownedShip(id string) *spaceminerpb.OwnedShip {
	if g.station == nil {
		return nil
	}
	for _, v := range g.station.OwnedShips {
		if v.ShipId == id {
			return v
		}
	}
	return nil
}
