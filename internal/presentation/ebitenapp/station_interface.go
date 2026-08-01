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

var stationTabs = []string{"CARGO", "HANGAR", "JOURNAL", "RANKS", "PROFILE"}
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
	if docked {
		state = "DOCKED · STATION SERVICES READY"
	}
	drawText(screen, g.content.world.StationName, float64(r.x+28*u), float64(r.y+24*u), 1.55*s, p.text)
	drawText(screen, state, float64(r.x+28*u), float64(r.y+58*u), .95*s, p.cyan)
	button(screen, stationCloseRect(r), "×  CLOSE", true, p, .82*s)
	tabWidth := (r.width - 56*u) / float32(len(stationTabs))
	for i, label := range stationTabs {
		x := r.x + 28*u + float32(i)*tabWidth
		clr := p.muted
		if i == g.stationTab {
			clr = p.text
			vector.FillRect(screen, x, r.y+90*u, tabWidth-6*u, max(2, 3*u), p.cyan, false)
		}
		drawText(screen, label, float64(x+10*u), float64(r.y+104*u), .92*s, clr)
	}
	vector.StrokeLine(screen, r.x+28*u, r.y+138*u, r.x+r.width-28*u, r.y+138*u, max(1, u), p.cyanSoft, true)
	body := rectangle{x: r.x + 34*u, y: r.y + 160*u, width: r.width - 68*u, height: r.height - 190*u}
	if g.station == nil {
		drawText(screen, "Waiting for authoritative station state…", float64(body.x), float64(body.y), 1.05*s, p.muted)
		return
	}
	switch g.stationTab {
	case 0:
		g.drawStationCargo(screen, body, p)
	case 1:
		g.drawHangar(screen, body, p)
	case 2:
		g.drawJournal(screen, body, p)
	case 3:
		g.drawLeaderboard(screen, body, p)
	case 4:
		g.drawProfile(screen, body, p)
	}
}

func (g *game) drawReturnSummary(screen *ebiten.Image, r rectangle, p uiPalette) {
	drawReferenceCanvas(screen, r, rectangle{width: r.width, height: r.height}, &g.stationSurface, func(surface *ebiten.Image, reference rectangle) {
		fillPanel(surface, reference, stationWorkspaceFill(p.panel), p.amber)
		u := min(reference.width/980, reference.height/690)
		s := g.settings.TextScale * float64(u)
		drawText(surface, "EXPEDITION COMPLETE", float64(28*u), float64(24*u), 1.45*s, p.text)
		drawText(surface, "RETURN TELEMETRY  ·  CARGO SECURED", float64(28*u), float64(58*u), .9*s, p.cyan)
		body := rectangle{x: 32 * u, y: 102 * u, width: reference.width - 64*u, height: reference.height - 220*u}
		g.drawExpeditionSummary(surface, body, p)
		canSell := g.station != nil && g.station.Docked && g.cargo != nil && len(g.cargo.Items) > 0 && !g.salePending
		button(surface, returnSummarySellRect(reference), "SELL CARGO", canSell, p, s)
		button(surface, returnSummaryEnterRect(reference), "ENTER STATION", g.station != nil && g.station.Docked, p, s)
		if g.salePending {
			drawText(surface, "SALE PENDING…", float64(32*u), float64(reference.height-26*u), .86*s, p.amber)
		}
	})
}

func returnSummarySellRect(r rectangle) rectangle {
	u := min(r.width/980, r.height/690)
	return rectangle{x: r.x + 32*u, y: r.y + r.height - 82*u, width: 270 * u, height: 48 * u}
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
	return rectangle{x: r.x + r.width - 146*u, y: r.y + 18*u, width: 118 * u, height: 36 * u}
}

func (g *game) drawStationCargo(screen *ebiten.Image, r rectangle, p uiPalette) {
	u := min(r.width/1052, r.height/590)
	s := g.settings.TextScale * float64(u)
	drawText(screen, "Returned cargo", float64(r.x), float64(r.y), 1.35*s, p.text)
	drawText(screen, "Values are server-authored. Selling converts the complete manifest immediately.", float64(r.x), float64(r.y+34*u), .95*s, p.muted)
	y, total := r.y+88*u, uint64(0)
	items := []*spaceminerpb.CargoItem(nil)
	if g.cargo != nil {
		items = append(items, g.cargo.Items...)
	}
	sort.Slice(items, func(i, j int) bool { return items[i].ResourceId < items[j].ResourceId })
	for _, item := range items {
		resource, ok := g.resource(item.ResourceId)
		name, price := "Unknown resource", uint32(0)
		if ok {
			name, price = resource.Name, resource.CreditValue
		}
		line := uint64(item.Quantity) * uint64(price)
		total += line
		drawText(screen, fmt.Sprintf("%s  × %d", name, item.Quantity), float64(r.x), float64(y), 1.05*s, p.text)
		drawText(screen, fmt.Sprintf("%d credits", line), float64(r.x+r.width-190*u), float64(y), 1.05*s, p.amber)
		y += 34 * u
	}
	if len(items) == 0 {
		drawText(screen, "Cargo hold empty — return with discoveries to sell.", float64(r.x), float64(y), 1.05*s, p.muted)
	}
	vector.StrokeLine(screen, r.x, r.y+r.height-120, r.x+r.width, r.y+r.height-120, 1, p.cyanSoft, true)
	drawText(screen, fmt.Sprintf("MANIFEST VALUE  %d CREDITS", total), float64(r.x), float64(r.y+r.height-92), 1.15*s, p.text)
	button(screen, stationCargoSellRect(r), "SELL ALL CARGO", g.station.Docked && len(items) > 0, p, s)
	if g.saleResult != nil {
		message := g.saleResult.Reason
		clr := p.amber
		if g.saleResult.Accepted {
			message = fmt.Sprintf("Sale complete · +%d credits · lifetime %d", g.saleResult.CreditsEarned, g.saleResult.LifetimeScore)
			clr = p.cyan
		}
		drawText(screen, message, float64(r.x), float64(r.y+r.height-28), .95*s, clr)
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
	progressValues := v.AchievementProgress
	if g.saleResult != nil && g.saleResult.Accepted {
		balance, lifetime = g.saleResult.Credits, g.saleResult.LifetimeScore
		if g.station != nil {
			accountStats, progressValues = g.station.Statistics, g.station.AchievementProgress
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
	y := r.y + 236*u
	drawText(screen, "CARGO & DISCOVERIES", float64(r.x), float64(y), .95*s, p.cyan)
	y += 32 * u
	for _, item := range v.Cargo {
		resource, _ := g.resource(item.ResourceId)
		drawText(screen, fmt.Sprintf("%s × %d", resource.Name, item.Quantity), float64(r.x), float64(y), s, p.text)
		y += 28 * u
	}
	if len(v.Cargo) == 0 {
		drawText(screen, "No cargo returned", float64(r.x), float64(y), s, p.muted)
		y += 28 * u
	}
	for _, id := range v.NewDiscoveryIds {
		resource, _ := g.resource(id)
		drawText(screen, "NEW DISCOVERY · "+resource.Name, float64(r.x), float64(y), s, p.amber)
		y += 28 * u
	}
	drawText(screen, fmt.Sprintf("Collection %d discovered", len(v.DiscoveryIds)), float64(r.x), float64(y+12*u), .92*s, p.muted)
	x := r.x + r.width*.54
	drawText(screen, "ACHIEVEMENT PROGRESS", float64(x), float64(r.y+236*u), .95*s, p.cyan)
	ay := r.y + 268*u
	rowStep := 30 * u
	maxRows := max(1, int((r.y+r.height-58*u-ay)/rowStep))
	for i, progress := range progressValues[:min(len(progressValues), maxRows)] {
		definition, _ := g.achievement(progress.AchievementId)
		state := fmt.Sprintf("%d / %d", progress.Current, progress.Threshold)
		if progress.Earned {
			state = "EARNED"
		}
		drawText(screen, elide(definition.Name+"  ·  "+state, 48), float64(x), float64(ay), s, p.text)
		ay += rowStep
		if i == maxRows-1 && len(progressValues) > maxRows {
			drawText(screen, fmt.Sprintf("+%d more", len(progressValues)-maxRows), float64(x), float64(ay), .9*s, p.muted)
		}
	}
	if g.saleResult != nil && g.saleResult.Accepted {
		drawText(screen, fmt.Sprintf("SALE  +%d credits   BALANCE %d   LIFETIME %d", g.saleResult.CreditsEarned, g.saleResult.Credits, g.saleResult.LifetimeScore), float64(x), float64(ay+16*u), 1.0*s, p.cyan)
	}
	drawText(screen, "Reopening this record is read-only; rewards are applied only by authoritative sale/progression operations.", float64(r.x), float64(r.y+r.height-34), .9*s, p.muted)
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
	if g.stationShipIndex >= len(ships) {
		g.stationShipIndex = 0
	}
	selected := ships[g.stationShipIndex]
	drawText(screen, "Hangar", float64(r.x), float64(r.y), 1.35*s, p.text)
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
	stats := []string{fmt.Sprintf("Speed %.0f", selected.Speed), fmt.Sprintf("Cargo %d CU", selected.CargoCapacity), fmt.Sprintf("Hull %.0f", selected.MaxHull), fmt.Sprintf("Battery %.0f  ·  regen %.1f/s", selected.BatteryCapacity, selected.EnergyRegeneration), fmt.Sprintf("Mining %.1f  ·  range %.0f  ·  drill %.1f", selected.MiningSpeed, selected.MiningRange, selected.DrillStrength), fmt.Sprintf("Radiation resistance %.1f", selected.RadiationResistance)}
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
	button(screen, stationHangarActionRect(r), action, enabled, p, s)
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
	drawText(screen, "Journey", float64(r.x), float64(r.y), 1.35*s, p.text)
	drawText(screen, fmt.Sprintf("Lifetime score %d  ·  Credits %d  ·  Furthest %.0f gu", g.station.LifetimeScore, g.station.Credits, g.station.Statistics.FurthestPoint), float64(r.x), float64(r.y+44*u), 1.05*s, p.text)
	drawText(screen, "COLLECTION", float64(r.x), float64(r.y+100*u), .95*s, p.cyan)
	y := r.y + 138*u
	for _, id := range g.station.DiscoveryIds {
		resource, ok := g.resource(id)
		name := id
		if ok {
			name = resource.Name
		}
		drawText(screen, name, float64(r.x), float64(y), s, p.text)
		y += 28 * u
	}
	unknown := max(0, len(g.content.resources)-len(g.station.DiscoveryIds))
	if unknown > 0 {
		drawText(screen, fmt.Sprintf("UNDISCOVERED · %d entries", unknown), float64(r.x), float64(y), s, p.muted)
	}
	x := r.x + r.width*.52
	drawText(screen, "ACHIEVEMENTS & TITLES", float64(x), float64(r.y+100*u), .95*s, p.cyan)
	y = r.y + 138*u
	for _, progress := range g.station.AchievementProgress {
		def, _ := g.achievement(progress.AchievementId)
		state := fmt.Sprintf("%d / %d", progress.Current, progress.Threshold)
		if progress.Earned {
			state = "EARNED"
		}
		drawText(screen, def.Name+"  ·  "+state, float64(x), float64(y), s, p.text)
		y += 30 * u
	}
	if len(g.station.Titles) > 0 {
		y += 16 * u
		drawText(screen, "TITLES", float64(x), float64(y), .9*s, p.amber)
		for i, title := range g.station.Titles {
			titleY := y + (26+float32(i)*25)*u
			if titleY > r.y+r.height-24*u {
				drawText(screen, fmt.Sprintf("+%d more", len(g.station.Titles)-i), float64(x), float64(titleY), .85*s, p.muted)
				break
			}
			drawText(screen, elide(title, 34), float64(x), float64(titleY), .92*s, p.amber)
		}
	}
}

func (g *game) drawLeaderboard(screen *ebiten.Image, r rectangle, p uiPalette) {
	u := min(r.width/1052, r.height/590)
	s := g.settings.TextScale * float64(u)
	drawText(screen, "Nearby ranks", float64(r.x), float64(r.y), 1.35*s, p.text)
	categoryWidth := r.width / float32(len(leaderboardCategories))
	for i, category := range leaderboardCategories {
		clr := p.muted
		if category == g.leaderboardCategory {
			clr = p.text
		}
		drawText(screen, strings.ReplaceAll(category, "_", " "), float64(r.x+float32(i)*categoryWidth), float64(r.y+50*u), .82*s, clr)
	}
	y := r.y + 112*u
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
	drawText(screen, "Player profile", float64(r.x), float64(r.y), 1.35*s, p.text)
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
	latest := v.LatestAchievementId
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
	latest := v.LatestAchievementId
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
	tabWidth := (r.width - 56*u) / float32(len(stationTabs))
	if y >= r.y+80*u && y <= r.y+140*u {
		index := int((x - (r.x + 28*u)) / tabWidth)
		if index >= 0 && index < len(stationTabs) {
			g.stationTab = index
			if index == 3 && g.session != nil {
				return g.session.GetLeaderboard(context.Background(), g.leaderboardCategory, "", 2)
			}
		}
		return nil
	}
	body := rectangle{x: r.x + 34*u, y: r.y + 160*u, width: r.width - 68*u, height: r.height - 190*u}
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
	bodyScale := min(body.width/1052, body.height/590)
	if g.stationTab == 3 && y >= body.y+28*bodyScale && y <= body.y+84*bodyScale {
		categoryWidth := body.width / float32(len(leaderboardCategories))
		index := int((x - body.x) / categoryWidth)
		if index >= 0 && index < len(leaderboardCategories) {
			g.leaderboardCategory = leaderboardCategories[index]
			g.leaderboard = nil
			return g.session.GetLeaderboard(context.Background(), g.leaderboardCategory, "", 2)
		}
	}
	return nil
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
	return rectangle{x: r.x + r.width - 230, y: r.y + r.height - 108, width: 230, height: 42}
}
func stationHangarActionRect(r rectangle) rectangle {
	return rectangle{x: r.x + r.width - 250, y: r.y + r.height - 78, width: 250, height: 42}
}
func stationHangarInsuranceRect(r rectangle) rectangle {
	return rectangle{x: r.x + r.width - 250, y: r.y + r.height - 128, width: 250, height: 42}
}
func button(screen *ebiten.Image, r rectangle, label string, enabled bool, p uiPalette, scale float64) {
	fill := p.cyanSoft
	textColor := p.text
	if !enabled {
		fill = color.RGBA{R: 35, G: 50, B: 62, A: 255}
		textColor = p.muted
	}
	vector.FillRect(screen, r.x, r.y, r.width, r.height, fill, false)
	drawText(screen, label, float64(r.x+16), float64(r.y+11), .92*scale, textColor)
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
