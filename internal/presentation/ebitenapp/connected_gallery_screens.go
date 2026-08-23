package ebitenapp

import (
	"fmt"
	"image/color"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/vector"
	gamecontent "github.com/ignoxx/spaceminer/internal/content"
	"github.com/ignoxx/spaceminer/internal/presentation"
	"github.com/ignoxx/spaceminer/internal/session"
)

func galleryNumber(value uint64) string {
	s := strconv.FormatUint(value, 10)
	for i := len(s) - 3; i > 0; i -= 3 {
		s = s[:i] + "," + s[i:]
	}
	return s
}

func galleryInitials(value string) string {
	parts := strings.Fields(value)
	if len(parts) == 0 {
		return "P"
	}
	result := []rune(strings.ToUpper(parts[0]))[:1]
	if len(parts) > 1 {
		result = append(result, []rune(strings.ToUpper(parts[len(parts)-1]))[0])
	}
	return string(result)
}

func (g *game) drawConnectedGalleryStation(screen *ebiten.Image, panel rectangle, p uiPalette) {
	drawGalleryDim(screen, float32(g.width), float32(g.height))
	l := stationWorkspaceLayoutFor(panel)
	u := min(panel.width/1080, panel.height/690)
	textScale := g.settings.TextScale * float64(u)
	drawGallerySurface(screen, panel, galleryPanelSurface())
	galleryText(screen, "STATION", panel.x+24*u, panel.y+18*u, galleryTitle, textScale, galleryTheme.Text)
	name := strings.TrimSpace(g.content.world.StationName)
	if name == "" {
		name = "Station"
	}
	galleryText(screen, name+" · safe zone", panel.x+24*u, panel.y+46*u, galleryCaption, textScale, galleryTheme.TextMuted)

	drawGallerySurface(screen, l.Credits, galleryControlSurface(galleryTheme.CanvasRaised, galleryTheme.BorderQuiet))
	drawAdaptiveIcon(screen, rectangle{l.Credits.x + 8*u, l.Credits.y, l.Credits.height, l.Credits.height}, adaptiveIconCredit, galleryTheme.Accent)
	credits := uint64(g.credits)
	if g.station != nil {
		credits = g.station.Credits
	}
	galleryTextRightVCenter(screen, galleryNumber(credits)+" CR", rectangle{l.Credits.x + l.Credits.height, l.Credits.y, l.Credits.width - l.Credits.height - 14*u, l.Credits.height}, galleryMono, textScale, galleryTheme.Text)
	drawGalleryIconButton(screen, l.Close, adaptiveIconClose, false, true)

	navIcons := []adaptiveIcon{adaptiveIconShip, adaptiveIconProfile, adaptiveIconTrophy}
	navLabels := []string{"Hangar", "Profile", "Leaderboards"}
	for i, r := range l.Nav {
		selected := i == g.stationTab
		drawGalleryNavigation(screen, r, navLabels[i], navIcons[i], selected, textScale)
		if selected {
			drawAdaptivePill(screen, rectangle{r.x - 10*u, r.y + 8*u, 3, r.height - 16*u}, galleryTheme.Accent)
		}
	}

	if g.station == nil {
		galleryText(screen, "Station data is synchronizing…", l.Content.x, l.Content.y+20*u, galleryBody, textScale, galleryTheme.TextMuted)
	} else {
		switch g.stationTab {
		case 1:
			g.drawConnectedGalleryProfile(screen, l.Content, u, textScale)
		case 2:
			g.drawConnectedGalleryRanks(screen, l.Content, u, textScale)
		default:
			g.drawConnectedGalleryHangar(screen, l.Content, p, u, textScale)
		}
	}
	drawGalleryButton(screen, l.Undock, "UNDOCK", galleryButtonPrimary, true, false, textScale)
}

func (g *game) drawConnectedGalleryHangar(screen *ebiten.Image, area rectangle, p uiPalette, u float32, textScale float64) {
	ships := append([]session.ShipDefinition(nil), g.content.ships...)
	sort.Slice(ships, func(i, j int) bool { return ships[i].Name < ships[j].Name })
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
	listW := min(300*u, area.width*.36)
	list := rectangle{area.x, area.y, listW, area.height}
	detail := rectangle{area.x + listW + 20*u, area.y, area.width - listW - 20*u, area.height}
	rows := stationHangarRows(list, len(ships), u)
	for i, ship := range ships[:len(rows)] {
		r := rows[i]
		owned := g.ownedShip(ship.ID)
		selected := i == g.stationShipIndex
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
		galleryText(screen, galleryFitText(ship.Name, r.x+r.width-textX-12*u, galleryHeading, textScale), textX, r.y+16*u, galleryHeading, textScale, nameTone)
		role := ship.Role
		roleTone := galleryTheme.TextMuted
		if owned == nil || !owned.Usable {
			role = "LOCKED · " + role
			roleTone = galleryTheme.Warning
		}
		galleryText(screen, galleryFitText(role, r.x+r.width-textX-12*u, galleryCaption, textScale), textX, r.y+44*u, galleryCaption, textScale, roleTone)
		status := "INSURED"
		switch {
		case owned == nil:
			status = galleryNumber(ship.CreditCost) + " CR"
		case ship.ID == g.station.SelectedShipId:
			status = "CURRENT SHIP"
		case !owned.Insured && ship.InsuranceMode != "never":
			status = "NO ACTIVE INSURANCE"
		}
		galleryText(screen, galleryFitText(status, r.x+r.width-textX-12*u, galleryCaption, textScale), textX, r.y+66*u, galleryCaption, textScale, galleryTheme.TextMuted)
	}

	ship := ships[g.stationShipIndex]
	drawGallerySurface(screen, detail, gallerySurfaceStyle{fill: galleryTheme.CanvasRaised, border: galleryTheme.BorderQuiet, radius: 12})
	pad := 22 * u
	inner := rectangle{detail.x + pad, detail.y + pad, detail.width - 2*pad, detail.height - 2*pad}
	portraitH := min(190*u, inner.height*.42)
	portrait := rectangle{inner.x, inner.y, min(300*u, inner.width*.42), portraitH}
	portraitStyle := gallerySurfaceStyle{fill: galleryTheme.CanvasRaised, border: galleryTheme.BorderQuiet, radius: 12, edgeLight: true}
	drawGallerySurface(screen, portrait, portraitStyle)
	g.drawShipPresentationIcon(screen, presentation.Point{X: portrait.x + portrait.width/2, Y: portrait.y + portrait.height/2}, min(portrait.width, portrait.height)*.7, ship, galleryTheme.Highlight, p)
	textX := portrait.x + portrait.width + 20*u
	galleryText(screen, galleryFitText(ship.Name, inner.x+inner.width-textX, galleryDisplay, textScale), textX, inner.y+6*u, galleryDisplay, textScale, galleryTheme.Text)
	galleryText(screen, galleryFitText(ship.Role, inner.x+inner.width-textX, galleryLabel, textScale), textX, inner.y+44*u, galleryLabel, textScale, galleryTheme.Accent)
	description := galleryFitText(ship.Description, inner.x+inner.width-textX, galleryBody, textScale)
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
	colW := (inner.width - gap) / 2
	for i, v := range stats {
		col, row := i%2, i/2
		drawGalleryMeter(screen, rectangle{inner.x + float32(col)*(colW+gap), statsTop + float32(row)*34*u, colW, 30 * u}, v.label, v.value, v.amount, galleryTheme.Accent, true, textScale)
	}

	actionY := inner.y + inner.height - 48*u
	primaryW := min(250*u, inner.width*.56)
	primary := rectangle{inner.x + inner.width - primaryW, actionY, primaryW, 48 * u}
	quietW := min(170*u, inner.width-primaryW-12*u)
	quiet := rectangle{primary.x - 12*u - quietW, actionY, quietW, 48 * u}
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

func (g *game) drawConnectedGalleryProfile(screen *ebiten.Image, area rectangle, u float32, textScale float64) {
	name := "Pilot"
	if g.session != nil && strings.TrimSpace(g.session.Initial.Identity.DisplayName) != "" {
		name = g.session.Initial.Identity.DisplayName
	}
	ship, _ := g.ship(g.station.SelectedShipId)
	title := g.station.SelectedTitle
	if title == "" {
		title = "Independent Prospector"
	}
	cardW := min(360*u, area.width*.4)
	gap := 20 * u
	card := rectangle{area.x, area.y, cardW, area.height}
	column := rectangle{area.x + cardW + gap, area.y, area.width - cardW - gap, area.height}
	pad := 22 * u
	drawGallerySurface(screen, card, gallerySurfaceStyle{fill: galleryTheme.CanvasRaised, border: galleryTheme.BorderQuiet, radius: 12})
	initials := rectangle{card.x + pad, card.y + pad, 84 * u, 84 * u}
	drawGallerySurface(screen, initials, gallerySurfaceStyle{fill: galleryMix(galleryTheme.SurfaceInteractive, galleryTheme.AccentSoft, .4), border: galleryTheme.Accent, radius: initials.width / 2, glow: true})
	galleryTextCentered(screen, galleryInitials(name), initials, galleryTitle, textScale, galleryTheme.Text)
	textX := initials.x + initials.width + 18*u
	galleryText(screen, galleryFitText(name, card.x+card.width-textX-pad, galleryTitle, textScale), textX, card.y+pad+8*u, galleryTitle, textScale, galleryTheme.Text)
	galleryText(screen, galleryFitText(title, card.x+card.width-textX-pad, galleryLabel, textScale), textX, card.y+pad+40*u, galleryLabel, textScale, galleryTheme.Accent)
	rows := []struct{ label, value string }{{"CURRENT SHIP", ship.Name}, {"LIFETIME SCORE", galleryNumber(g.station.LifetimeScore) + " CR"}, {"CREDITS", galleryNumber(g.station.Credits) + " CR"}, {"EXPLORATION", fmt.Sprintf("%d expeditions · %.0f GU", g.station.Statistics.Expeditions, g.station.Statistics.Distance)}, {"FURTHEST POINT", fmt.Sprintf("%.0f GU", g.station.Statistics.FurthestPoint)}}
	y := card.y + pad + 112*u
	for _, row := range rows {
		galleryText(screen, row.label, card.x+pad, y, galleryCaption, textScale, galleryTheme.TextMuted)
		galleryText(screen, galleryFitText(row.value, card.width-2*pad, galleryBody, textScale), card.x+pad, y+22*u, galleryBody, textScale, galleryTheme.Text)
		y += 58 * u
	}
	drawGallerySurface(screen, column, gallerySurfaceStyle{fill: galleryTheme.SurfaceRaised, border: galleryTheme.BorderQuiet, radius: 12})
	galleryText(screen, "PROGRESS", column.x+pad, column.y+pad, galleryLabel, textScale, galleryTheme.TextMuted)
	discovered, total := len(g.station.DiscoveryIds), max(1, len(g.content.resources))
	shipsOwned := len(g.station.OwnedShips)
	shipTotal := max(1, len(g.content.ships))
	drawGalleryMeter(screen, rectangle{column.x + pad, column.y + pad + 32*u, column.width - 2*pad, 30 * u}, "Discoveries", fmt.Sprintf("%d / %d", discovered, total), float32(discovered)/float32(total), galleryTheme.Accent, true, textScale)
	drawGalleryMeter(screen, rectangle{column.x + pad, column.y + pad + 68*u, column.width - 2*pad, 30 * u}, "Ships collected", fmt.Sprintf("%d / %d", shipsOwned, shipTotal), float32(shipsOwned)/float32(shipTotal), galleryTheme.Accent, true, textScale)
	galleryText(screen, "LATEST ACHIEVEMENTS", column.x+pad, column.y+pad+150*u, galleryLabel, textScale, galleryTheme.TextMuted)
	shown := 0
	for i := len(g.station.AchievementProgress) - 1; i >= 0 && shown < 4; i-- {
		progress := g.station.AchievementProgress[i]
		if !progress.Earned {
			continue
		}
		definition, _ := g.achievement(progress.AchievementId)
		row := rectangle{column.x + pad, column.y + pad + 182*u + float32(shown)*44*u, column.width - 2*pad, 38 * u}
		drawGallerySurface(screen, row, gallerySurfaceStyle{fill: galleryTheme.SurfaceInteractive, border: galleryTheme.BorderQuiet, radius: 4})
		drawAdaptiveIcon(screen, rectangle{row.x + 4*u, row.y, row.height, row.height}, adaptiveIconTrophy, galleryTheme.Accent)
		galleryTextVCenter(screen, galleryFitText(definition.Name, row.width-row.height-16*u, galleryCaption, textScale), rectangle{row.x + row.height + 8*u, row.y, row.width - row.height - 12*u, row.height}, galleryCaption, textScale, galleryTheme.Text)
		shown++
	}
	if shown == 0 {
		galleryText(screen, "No achievements earned yet.", column.x+pad, column.y+pad+188*u, galleryBody, textScale, galleryTheme.TextMuted)
	}
}

func (g *game) drawConnectedGalleryRanks(screen *ebiten.Image, area rectangle, u float32, textScale float64) {
	labels := []string{"LIFETIME", "DISCOVERIES", "SHIPS", "FURTHEST", "LARGEST HAUL"}
	control := rectangle{area.x, area.y, min(760*u, area.width), 40 * u}
	selected := 0
	for i, v := range leaderboardCategories {
		if v == g.leaderboardCategory {
			selected = i
		}
	}
	drawGallerySegmented(screen, control, labels, selected, textScale)
	y := control.y + control.height + 22*u
	if g.leaderboard == nil {
		galleryText(screen, "Ranks unavailable", area.x, y, galleryBody, textScale, galleryTheme.TextMuted)
		return
	}
	for i, rank := range g.leaderboard.Ranks {
		row := rectangle{area.x, y + float32(i)*60*u, control.width, 52 * u}
		fill, border := galleryTheme.SurfaceInteractive, galleryTheme.BorderQuiet
		if rank.IsRequester {
			fill, border = galleryMix(fill, galleryTheme.AccentSoft, .48), galleryTheme.Accent
		}
		drawGallerySurface(screen, row, galleryControlSurface(fill, border))
		badge := rectangle{row.x + 12*u, row.y + (row.height-32*u)/2, 32 * u, 32 * u}
		drawGallerySurface(screen, badge, galleryControlSurface(galleryTheme.CanvasRaised, galleryTheme.BorderQuiet))
		tone := galleryTheme.TextMuted
		if rank.IsRequester {
			tone = galleryTheme.Accent
		}
		galleryTextCentered(screen, fmt.Sprintf("%d", rank.Rank), badge, galleryLabel, textScale, tone)
		galleryTextVCenter(screen, galleryFitText(rank.DisplayName, row.width-220*u, galleryBody, textScale), rectangle{badge.x + badge.width + 14*u, row.y, row.width - badge.width - 180*u, row.height}, galleryBody, textScale, galleryTheme.Text)
		galleryTextRightVCenter(screen, fmt.Sprintf("%.0f", rank.Value), rectangle{row.x + row.width - 160*u, row.y, 144 * u, row.height}, galleryMono, textScale, tone)
	}
}

type connectedReturnLayout struct {
	panel, close, later, sell, enter rectangle
	scale                            float32
}

func (g *game) connectedGalleryReturnLayout() connectedReturnLayout {
	u := min(float32(1.5), max(float32(.75), float32(g.settings.UIScale)))
	w := min(560*u, float32(g.width)-64)
	if g.saleResult != nil && g.saleResult.Accepted {
		h := min(340*u, float32(g.height)-64)
		panel := rectangle{(float32(g.width) - w) / 2, (float32(g.height) - h) / 2, w, h}
		return connectedReturnLayout{panel: panel, enter: rectangle{panel.x + panel.width/2 - 140*u, panel.y + panel.height - 78*u, 280 * u, 52 * u}, scale: u}
	}
	count := 0
	if g.cargo != nil {
		count = len(g.cargo.Items)
	}
	h := min(96*u+52*u*float32(count)+60*u+124*u, float32(g.height)-64)
	panel := rectangle{(float32(g.width) - w) / 2, (float32(g.height) - h) / 2, w, h}
	return connectedReturnLayout{panel: panel, close: rectangle{panel.x + panel.width - 58*u, panel.y + 14*u, 42 * u, 42 * u}, later: rectangle{panel.x + 24*u, panel.y + panel.height - 118*u, panel.width - 48*u, 42 * u}, sell: rectangle{panel.x + 24*u, panel.y + panel.height - 64*u, panel.width - 48*u, 52 * u}, scale: u}
}

func (g *game) drawConnectedGalleryReturn(screen *ebiten.Image, _ rectangle, p uiPalette) {
	drawGalleryDim(screen, float32(g.width), float32(g.height))
	layout := g.connectedGalleryReturnLayout()
	u := layout.scale
	textScale := g.settings.TextScale * float64(u)
	panel := layout.panel
	if g.saleResult != nil && g.saleResult.Accepted {
		drawGallerySurface(screen, panel, galleryPanelSurface())
		galleryTextCentered(screen, "CARGO SOLD", rectangle{panel.x, panel.y + 36*u, panel.width, 30 * u}, galleryLabel, textScale, galleryTheme.TextMuted)
		galleryTextCentered(screen, "+"+galleryNumber(g.saleResult.CreditsEarned)+" CR", rectangle{panel.x, panel.y + 74*u, panel.width, 56 * u}, galleryDisplay, textScale, galleryTheme.Accent)
		galleryTextCentered(screen, fmt.Sprintf("Lifetime score now %s CR", galleryNumber(g.saleResult.LifetimeScore)), rectangle{panel.x, panel.y + 142*u, panel.width, 28 * u}, galleryBody, textScale, galleryTheme.TextMuted)
		if g.expeditionSummary != nil && len(g.expeditionSummary.NewDiscoveryIds) > 0 {
			name := "New discovery"
			if resource, ok := g.resource(g.expeditionSummary.NewDiscoveryIds[0]); ok {
				name = resource.Name
			}
			chip := rectangle{panel.x + panel.width/2 - 160*u, panel.y + 190*u, 320 * u, 40 * u}
			drawGallerySurface(screen, chip, gallerySurfaceStyle{fill: galleryTheme.SurfaceRaised, border: galleryMix(galleryTheme.BorderQuiet, galleryTheme.Warning, .5), radius: chip.height / 2, shadow: true})
			galleryTextCentered(screen, galleryFitText("NEW DISCOVERY · "+name, chip.width-24*u, galleryCaption, textScale), chip, galleryCaption, textScale, galleryTheme.Warning)
		}
		drawGalleryButton(screen, layout.enter, "CONTINUE TO STATION", galleryButtonPrimary, true, false, textScale)
		return
	}
	items := []*cargoLine{}
	total := uint64(0)
	if g.cargo != nil {
		for _, item := range g.cargo.Items {
			resource, ok := g.resource(item.ResourceId)
			name := item.ResourceId
			price := uint32(0)
			if ok {
				name, price = resource.Name, resource.CreditValue
			}
			line := uint64(item.Quantity) * uint64(price)
			total += line
			items = append(items, &cargoLine{name: name, quantity: item.Quantity, price: price, value: line})
		}
	}
	rowStep := 52 * u
	drawGallerySurface(screen, panel, galleryPanelSurface())
	galleryText(screen, "SELL CARGO", panel.x+24*u, panel.y+20*u, galleryTitle, textScale, galleryTheme.Text)
	galleryText(screen, "Docked at "+g.content.world.StationName, panel.x+24*u, panel.y+50*u, galleryCaption, textScale, galleryTheme.TextMuted)
	drawGalleryIconButton(screen, layout.close, adaptiveIconClose, false, true)
	y := panel.y + 86*u
	visibleItems := items
	maxRows := max(1, int((layout.later.y-72*u-y)/rowStep))
	hiddenItems := 0
	if len(visibleItems) > maxRows {
		hiddenItems = len(visibleItems) - maxRows + 1
		visibleItems = visibleItems[:maxRows-1]
	}
	for _, item := range visibleItems {
		row := rectangle{panel.x + 20*u, y, panel.width - 40*u, rowStep - 10*u}
		drawGallerySurface(screen, row, galleryControlSurface(galleryTheme.CanvasRaised, galleryTheme.BorderQuiet))
		vector.FillCircle(screen, row.x+16*u, row.y+row.height/2, 5*u, galleryTheme.Accent, true)
		galleryTextVCenter(screen, galleryFitText(item.name, row.width*.42, galleryLabel, textScale), rectangle{row.x + 32*u, row.y, row.width * .42, row.height}, galleryLabel, textScale, galleryTheme.Text)
		galleryTextRightVCenter(screen, fmt.Sprintf("%d × %d", item.quantity, item.price), rectangle{row.x + row.width*.48, row.y, row.width * .23, row.height}, galleryCaption, textScale, galleryTheme.TextMuted)
		galleryTextRightVCenter(screen, galleryNumber(item.value)+" CR", rectangle{row.x + row.width*.72, row.y, row.width*.25 - 16*u, row.height}, galleryMono, textScale, galleryTheme.Text)
		y += rowStep
	}
	if hiddenItems > 0 {
		row := rectangle{panel.x + 20*u, y, panel.width - 40*u, rowStep - 10*u}
		drawGallerySurface(screen, row, galleryControlSurface(galleryTheme.CanvasRaised, galleryTheme.BorderQuiet))
		galleryTextVCenter(screen, fmt.Sprintf("%d MORE RESOURCE TYPES", hiddenItems), rectangle{row.x + 16*u, row.y, row.width - 32*u, row.height}, galleryCaption, textScale, galleryTheme.TextMuted)
		y += rowStep
	}
	divider := y + 8*u
	vector.StrokeLine(screen, panel.x+24*u, divider, panel.x+panel.width-24*u, divider, 1, galleryTheme.Border, true)
	galleryTextVCenter(screen, "TOTAL VALUE", rectangle{panel.x + 24*u, divider + 6*u, panel.width * .5, 52 * u}, galleryLabel, textScale, galleryTheme.TextMuted)
	galleryTextRightVCenter(screen, galleryNumber(total)+" CR", rectangle{panel.x + panel.width*.5, divider + 2*u, panel.width*.5 - 24*u, 56 * u}, galleryDisplay, textScale, galleryTheme.Accent)
	drawGalleryButton(screen, layout.later, "NOT NOW", galleryButtonQuiet, true, false, textScale)
	drawGalleryButton(screen, layout.sell, "SELL ALL CARGO · "+galleryNumber(total)+" CR", galleryButtonPrimary, len(items) > 0 && !g.salePending, false, textScale)
}

type cargoLine struct {
	name            string
	quantity, price uint32
	value           uint64
}

func (g *game) drawConnectedGallerySettings(screen *ebiten.Image, outer rectangle) {
	l := settingsPanelLayout(outer)
	drawGalleryDim(screen, float32(g.width), float32(g.height))
	drawGallerySurface(screen, l.Panel, galleryPanelSurface())
	textScale := g.settings.TextScale * float64(min(l.Panel.width/960, l.Panel.height/600))
	galleryText(screen, "SHIP SYSTEMS", l.Panel.x+24, l.Panel.y+20, galleryTitle, textScale, galleryTheme.Text)
	galleryText(screen, "Presentation · audio · pilot signal · command keys", l.Panel.x+24, l.Panel.y+48, galleryCaption, textScale, galleryTheme.TextMuted)
	drawGalleryIconButton(screen, l.Close, adaptiveIconClose, false, true)

	cards := []struct {
		bounds          rectangle
		title, subtitle string
	}{
		{l.World, "WORLD PRESENTATION", "Renderer behavior"},
		{l.Audio, "MASTER AUDIO", "Client mix"},
		{l.Presence, "PILOT SIGNAL", "Identity and communication"},
		{l.KeyBindings, "COMMAND KEYS", "Flight bindings"},
	}
	for _, card := range cards {
		drawGallerySurface(screen, card.bounds, gallerySurfaceStyle{fill: galleryTheme.CanvasRaised, border: galleryTheme.BorderQuiet, radius: 9})
		galleryText(screen, card.title, card.bounds.x+14, card.bounds.y+14, galleryLabel, textScale, galleryTheme.Text)
		galleryText(screen, card.subtitle, card.bounds.x+14, card.bounds.y+36, galleryCaption, textScale, galleryTheme.TextMuted)
	}

	now := time.Now()
	drawToggleTile := func(id, label, detail string, on bool) {
		row := l.Rows[id]
		hovered, pressed := galleryPointerState(row)
		fill, border := galleryTheme.SurfaceInteractive, galleryTheme.BorderQuiet
		if pressed {
			fill, border = galleryTheme.SurfacePressed, galleryTheme.Accent
		} else if hovered {
			fill, border = galleryTheme.SurfaceHover, galleryTheme.Border
		}
		drawGallerySurface(screen, row, galleryControlSurface(fill, border))
		galleryText(screen, label, row.x+12, row.y+13, galleryLabel, textScale, galleryTheme.Text)
		galleryText(screen, galleryFitText(detail, row.width-80, galleryCaption, textScale), row.x+12, row.y+38, galleryCaption, textScale, galleryTheme.TextMuted)
		duration := 160 * time.Millisecond
		if g.settings.ReducedEffects {
			duration = 80 * time.Millisecond
		}
		target := float32(0)
		if on {
			target = 1
		}
		progress := g.galleryAnimate("settings-toggle:"+id, target, duration, now)
		drawGalleryToggle(screen, rectangle{row.x + row.width - 58, row.y + (row.height-20)/2, 46, 20}, progress, hovered)
	}
	drawSliderTile := func(id, label, value string, amount float64) {
		row := l.Rows[id]
		hovered, pressed := galleryPointerState(row)
		fill, border := galleryTheme.SurfaceInteractive, galleryTheme.BorderQuiet
		if pressed || g.settingsSlider == id {
			border = galleryTheme.Accent
		} else if hovered {
			fill, border = galleryTheme.SurfaceHover, galleryTheme.Border
		}
		drawGallerySurface(screen, row, galleryControlSurface(fill, border))
		galleryTextVCenter(screen, label, rectangle{row.x + 12, row.y, row.width * .55, row.height * .58}, galleryLabel, textScale, galleryTheme.Text)
		galleryTextRightVCenter(screen, value, rectangle{row.x + row.width*.58, row.y, row.width*.42 - 12, row.height * .58}, galleryMono, textScale, galleryTheme.Accent)
		track := settingsSliderTrack(row)
		drawGallerySlider(screen, track, float32(amount), hovered || g.settingsSlider == id)
	}

	drawToggleTile("vsync", "V-SYNC", "Smooth frame pacing", g.settings.VSync)
	drawToggleTile("background", "STARFIELD", "World atmosphere", g.settings.SpaceBackground)
	drawToggleTile("reduced", "CALM EFFECTS", "Lower bloom and motion", g.settings.ReducedEffects)
	quality := l.Rows["quality"]
	qualityHover, qualityPressed := galleryPointerState(quality)
	qualityFill, qualityBorder := galleryTheme.SurfaceInteractive, galleryTheme.BorderQuiet
	if qualityPressed {
		qualityFill, qualityBorder = galleryTheme.SurfacePressed, galleryTheme.Accent
	} else if qualityHover {
		qualityFill, qualityBorder = galleryTheme.SurfaceHover, galleryTheme.Border
	}
	drawGallerySurface(screen, quality, galleryControlSurface(qualityFill, qualityBorder))
	galleryText(screen, "SKY DETAIL", quality.x+12, quality.y+12, galleryLabel, textScale, galleryTheme.Text)
	qualityIndex := map[string]int{backgroundQualityLow: 0, backgroundQualityMedium: 1, backgroundQualityHigh: 2}[g.settings.BackgroundQuality]
	drawGallerySegmented(screen, rectangle{quality.x + 12, quality.y + quality.height - 38, quality.width - 24, 28}, []string{"LOW", "MED", "HIGH"}, qualityIndex, textScale*.9)

	drawSliderTile("volume", "OUTPUT", settingsPercent(g.settings.MasterVolume), settingsSliderFraction("volume", g.settings.MasterVolume))
	drawToggleTile("indicators", "SHAPE CUES", "", g.settings.ColorblindIndicators)
	drawToggleTile("own_label", "OWN CALLSIGN", "", g.settings.ShowOwnShipLabel)
	drawToggleTile("chat", "GLOBAL COMMS", "", panelExpanded(g.settings, "chat"))

	for _, action := range []string{"lock_heading", "mine", "world_map", "cancel_autopilot", "station", "settings", "controls"} {
		row := l.Rows[action]
		hovered, pressed := galleryPointerState(row)
		fill, border := galleryTheme.SurfaceInteractive, galleryTheme.BorderQuiet
		if pressed {
			fill, border = galleryTheme.SurfacePressed, galleryTheme.Accent
		} else if hovered {
			fill, border = galleryTheme.SurfaceHover, galleryTheme.Border
		}
		drawGallerySurface(screen, row, galleryControlSurface(fill, border))
		binding := strings.ToUpper(g.settings.Bindings[action])
		if g.rebindingAction == action {
			binding = "PRESS"
			border = galleryTheme.Warning
		}
		keyWidth := min(float32(86), row.width*.36)
		key := rectangle{row.x + row.width - keyWidth - 10, row.y + 9, keyWidth, row.height - 18}
		drawGallerySurface(screen, key, galleryControlSurface(galleryTheme.CanvasRaised, border))
		galleryTextVCenter(screen, galleryFitText(settingActionLabel(action), row.width-keyWidth-32, galleryCaption, textScale), rectangle{row.x + 12, row.y, row.width - keyWidth - 30, row.height}, galleryCaption, textScale, galleryTheme.Text)
		galleryTextCentered(screen, galleryFitText(binding, key.width-12, galleryMono, textScale), key, galleryMono, textScale, func() color.RGBA {
			if g.rebindingAction == action {
				return galleryTheme.Warning
			}
			return galleryTheme.Accent
		}())
	}
	if g.bindingFeedback != "" {
		galleryTextRightVCenter(screen, galleryFitText(g.bindingFeedback, l.KeyBindings.width*.58, galleryCaption, textScale), rectangle{l.KeyBindings.x + l.KeyBindings.width*.4, l.KeyBindings.y + 12, l.KeyBindings.width*.58 - 14, 30}, galleryCaption, textScale, galleryTheme.Warning)
	}
}

func (g *game) drawConnectedGalleryControls(screen *ebiten.Image, panel rectangle) {
	drawGalleryDim(screen, float32(g.width), float32(g.height))
	drawGallerySurface(screen, panel, galleryPanelSurface())
	u := min(panel.width/880, panel.height/640)
	textScale := g.settings.TextScale * float64(u)
	galleryText(screen, "CONTROLS", panel.x+24*u, panel.y+20*u, galleryTitle, textScale, galleryTheme.Text)
	galleryText(screen, "Flight systems", panel.x+24*u, panel.y+48*u, galleryCaption, textScale, galleryTheme.TextMuted)
	close := controlsCloseRect(panel)
	drawGalleryIconButton(screen, close, adaptiveIconClose, false, true)
	lines := controlReference(g.settings)
	content := rectangle{panel.x + 24*u, panel.y + 84*u, panel.width - 48*u, panel.height - 112*u}
	gap, columnGap := 8*u, 18*u
	columnWidth := (content.width - columnGap) / 2
	rowHeight := 52 * u
	for i, line := range lines {
		col := i / 6
		rowIndex := i % 6
		if col > 1 {
			break
		}
		r := rectangle{content.x + float32(col)*(columnWidth+columnGap), content.y + float32(rowIndex)*(rowHeight+gap), columnWidth, rowHeight}
		drawGallerySurface(screen, r, galleryControlSurface(galleryTheme.SurfaceInteractive, galleryTheme.BorderQuiet))
		key := rectangle{r.x + 10*u, r.y + 9*u, min(118*u, r.width*.32), r.height - 18*u}
		drawGallerySurface(screen, key, galleryControlSurface(galleryTheme.CanvasRaised, galleryTheme.BorderQuiet))
		galleryTextCentered(screen, galleryFitText(strings.ToUpper(line.Input), key.width-12*u, galleryMono, textScale), key, galleryMono, textScale, galleryTheme.Accent)
		galleryTextVCenter(screen, galleryFitText(line.Action, r.width-key.width-34*u, galleryCaption, textScale), rectangle{key.x + key.width + 14*u, r.y, r.width - key.width - 34*u, r.height}, galleryCaption, textScale, galleryTheme.Text)
	}
}

func (g *game) drawConnectedGalleryProfileOverlay(screen *ebiten.Image, panel rectangle, p uiPalette) {
	drawGalleryDim(screen, float32(g.width), float32(g.height))
	drawGallerySurface(screen, panel, galleryPanelSurface())
	u := min(panel.width/940, panel.height/590)
	textScale := g.settings.TextScale * float64(u)
	galleryText(screen, "PUBLIC PROFILE", panel.x+24*u, panel.y+20*u, galleryTitle, textScale, galleryTheme.Text)
	drawGalleryIconButton(screen, profileCloseRect(panel), adaptiveIconClose, false, true)
	if g.profile == nil {
		galleryText(screen, "Profile unavailable", panel.x+24*u, panel.y+88*u, galleryBody, textScale, galleryTheme.TextMuted)
		return
	}
	v := g.profile
	ship, _ := g.ship(v.CurrentShipId)
	title := strings.TrimSpace(v.Title)
	if title == "" {
		title = "Independent Prospector"
	}
	area := rectangle{panel.x + 24*u, panel.y + 82*u, panel.width - 48*u, panel.height - 108*u}
	cardW := min(360*u, area.width*.4)
	gap := 20 * u
	card := rectangle{area.x, area.y, cardW, area.height}
	column := rectangle{area.x + cardW + gap, area.y, area.width - cardW - gap, area.height}
	pad := 22 * u
	drawGallerySurface(screen, card, gallerySurfaceStyle{fill: galleryTheme.CanvasRaised, border: galleryTheme.BorderQuiet, radius: 12})
	initials := rectangle{card.x + pad, card.y + pad, 84 * u, 84 * u}
	drawGallerySurface(screen, initials, gallerySurfaceStyle{fill: galleryMix(galleryTheme.SurfaceInteractive, galleryTheme.AccentSoft, .4), border: galleryTheme.Accent, radius: initials.width / 2, glow: true})
	galleryTextCentered(screen, galleryInitials(v.DisplayName), initials, galleryTitle, textScale, galleryTheme.Text)
	textX := initials.x + initials.width + 18*u
	galleryText(screen, galleryFitText(v.DisplayName, card.x+card.width-textX-pad, galleryTitle, textScale), textX, card.y+pad+8*u, galleryTitle, textScale, galleryTheme.Text)
	galleryText(screen, galleryFitText(title, card.x+card.width-textX-pad, galleryLabel, textScale), textX, card.y+pad+40*u, galleryLabel, textScale, galleryTheme.Accent)
	rows := []struct{ label, value string }{{"CURRENT SHIP", ship.Name}, {"LIFETIME SCORE", galleryNumber(v.LifetimeScore) + " CR"}, {"SHIPS COLLECTED", fmt.Sprintf("%d", v.ShipsCollected)}, {"DISCOVERIES", fmt.Sprintf("%d", v.DiscoveriesCollected)}, {"FURTHEST POINT", fmt.Sprintf("%.0f GU", v.FurthestExpedition)}}
	y := card.y + pad + 112*u
	for _, row := range rows {
		galleryText(screen, row.label, card.x+pad, y, galleryCaption, textScale, galleryTheme.TextMuted)
		galleryText(screen, galleryFitText(row.value, card.width-2*pad, galleryBody, textScale), card.x+pad, y+22*u, galleryBody, textScale, galleryTheme.Text)
		y += 58 * u
	}
	drawGallerySurface(screen, column, gallerySurfaceStyle{fill: galleryTheme.SurfaceRaised, border: galleryTheme.BorderQuiet, radius: 12})
	galleryText(screen, "PUBLIC RECORD", column.x+pad, column.y+pad, galleryLabel, textScale, galleryTheme.TextMuted)
	drawGalleryMeter(screen, rectangle{column.x + pad, column.y + pad + 38*u, column.width - 2*pad, 30 * u}, "Largest cargo haul", fmt.Sprintf("%d CU", v.LargestCargoHaul), min(1, float32(v.LargestCargoHaul)/100), galleryTheme.Accent, true, textScale)
	drawGalleryMeter(screen, rectangle{column.x + pad, column.y + pad + 78*u, column.width - 2*pad, 30 * u}, "Furthest expedition", fmt.Sprintf("%.0f GU", v.FurthestExpedition), min(1, float32(v.FurthestExpedition)/10000), galleryTheme.Accent, true, textScale)
	latest := g.achievementLabel(v.LatestAchievementId)
	if latest == "" {
		latest = "No featured achievement"
	}
	galleryText(screen, "FEATURED ACHIEVEMENT", column.x+pad, column.y+pad+150*u, galleryLabel, textScale, galleryTheme.TextMuted)
	row := rectangle{column.x + pad, column.y + pad + 182*u, column.width - 2*pad, 48 * u}
	drawGallerySurface(screen, row, galleryControlSurface(galleryTheme.SurfaceInteractive, galleryTheme.BorderQuiet))
	drawAdaptiveIcon(screen, rectangle{row.x + 6*u, row.y, row.height, row.height}, adaptiveIconTrophy, galleryTheme.Accent)
	galleryTextVCenter(screen, galleryFitText(latest, row.width-row.height-18*u, galleryBody, textScale), rectangle{row.x + row.height + 8*u, row.y, row.width - row.height - 14*u, row.height}, galleryBody, textScale, galleryTheme.Text)
}

func (g *game) drawConnectedGalleryDeath(screen *ebiten.Image, p uiPalette) {
	drawGalleryDim(screen, float32(g.width), float32(g.height))
	panel := g.connectedGalleryDeathPanel()
	u := min(panel.width/760, panel.height/430)
	textScale := g.settings.TextScale * float64(u)
	style := galleryPanelSurface()
	style.border = galleryMix(galleryTheme.BorderQuiet, galleryTheme.Warning, .5)
	drawGallerySurface(screen, panel, style)
	galleryText(screen, "SHIP LOST", panel.x+28*u, panel.y+24*u, galleryTitle, textScale, galleryTheme.Warning)
	galleryText(screen, "Emergency recovery", panel.x+28*u, panel.y+54*u, galleryCaption, textScale, galleryTheme.TextMuted)
	notice := g.deathNotice
	if notice == nil {
		galleryText(screen, "Recovery state unavailable", panel.x+28*u, panel.y+116*u, galleryBody, textScale, galleryTheme.TextMuted)
		return
	}
	ship, _ := g.ship(notice.ShipId)
	name := ship.Name
	if name == "Unknown ship" {
		name = notice.ShipId
	}
	portrait := rectangle{panel.x + panel.width - 250*u, panel.y + 86*u, 202 * u, 202 * u}
	drawGallerySurface(screen, portrait, gallerySurfaceStyle{fill: galleryTheme.CanvasRaised, border: galleryTheme.BorderQuiet, radius: 12, edgeLight: true})
	g.drawShipPresentationIcon(screen, presentation.Point{X: portrait.x + portrait.width/2, Y: portrait.y + portrait.height/2}, portrait.width*.7, ship, galleryTheme.Warning, p)
	galleryTextCentered(screen, galleryFitText(name, portrait.width-20*u, galleryLabel, textScale), rectangle{portrait.x, portrait.y + portrait.height + 10*u, portrait.width, 28 * u}, galleryLabel, textScale, galleryTheme.Text)
	status := "SHIP NOT RECOVERED"
	tone := galleryTheme.Warning
	if notice.Recovered {
		status = "INSURANCE RECOVERED THIS SHIP"
		tone = galleryTheme.Accent
	}
	galleryText(screen, status, panel.x+28*u, panel.y+112*u, galleryHeading, textScale, tone)
	rows := []struct{ label, value string }{{"SHIP RECORD", fmt.Sprintf("%d expeditions · %.0f GU · %d CU", notice.ShipExpeditions, notice.ShipDistance, notice.ShipCargoUnits)}, {"RECOVERY HULL", fmt.Sprintf("%.0f", notice.RecoveryHull)}, {"RECOVERY ENERGY", fmt.Sprintf("%.0f", notice.RecoveryEnergy)}}
	y := panel.y + 158*u
	for _, row := range rows {
		galleryText(screen, row.label, panel.x+28*u, y, galleryCaption, textScale, galleryTheme.TextMuted)
		galleryText(screen, galleryFitText(row.value, panel.width-330*u, galleryBody, textScale), panel.x+28*u, y+21*u, galleryBody, textScale, galleryTheme.Text)
		y += 55 * u
	}
	cargo := "CARGO LOST"
	if !notice.CargoLost {
		cargo = "CARGO RETAINED"
	}
	chip := rectangle{panel.x + 28*u, panel.y + 318*u, 210 * u, 38 * u}
	drawGallerySurface(screen, chip, galleryControlSurface(galleryTheme.SurfaceInteractive, galleryTheme.BorderQuiet))
	galleryTextCentered(screen, cargo, chip, galleryCaption, textScale, func() color.RGBA {
		if notice.CargoLost {
			return galleryTheme.Warning
		}
		return galleryTheme.Accent
	}())
	drawGalleryButton(screen, deathNoticeOpenHangarRect(panel), "OPEN HANGAR", galleryButtonPrimary, true, false, textScale)
}

func (g *game) connectedGalleryDeathPanel() rectangle {
	u := min(float32(1.5), max(float32(.75), float32(g.settings.UIScale)))
	w := min(760*u, float32(g.width)-64)
	h := min(430*u, float32(g.height)-64)
	return rectangle{(float32(g.width) - w) / 2, (float32(g.height) - h) / 2, w, h}
}

func (g *game) drawConnectedGalleryRecovery(screen *ebiten.Image) {
	drawGalleryDim(screen, float32(g.width), float32(g.height))
	u := min(float32(1.5), max(float32(.75), float32(g.settings.UIScale)))
	panel := rectangle{float32(g.width)/2 - 210*u, float32(g.height)/2 - 34*u, 420 * u, 68 * u}
	drawGallerySurface(screen, panel, galleryCardSurface())
	drawAdaptiveIcon(screen, rectangle{panel.x + 14*u, panel.y + 14*u, 40 * u, 40 * u}, adaptiveIconTarget, galleryTheme.Accent)
	galleryTextVCenter(screen, "SYNCHRONIZING WORLD STATE", rectangle{panel.x + 68*u, panel.y, panel.width - 86*u, panel.height}, galleryLabel, g.settings.TextScale*float64(u), galleryTheme.Text)
}
