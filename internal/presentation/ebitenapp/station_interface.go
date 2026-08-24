package ebitenapp

import (
	"context"
	"fmt"

	"github.com/hajimehoshi/ebiten/v2"
	gamecontent "github.com/ignoxx/spaceminer/internal/content"
	"github.com/ignoxx/spaceminer/internal/session"
	spaceminerpb "github.com/ignoxx/spaceminer/proto/spaceminer/v1"
)

var stationTabs = []string{"HANGAR", "PROFILE", "LEADERBOARDS"}
var leaderboardCategories = []string{"lifetime_score", "discoveries_collected", "ships_collected", "furthest_expedition", "largest_cargo_haul"}

type stationWorkspaceLayout struct {
	Panel, Header, Close, Credits, Content, Footer, Undock rectangle
	Nav                                                    []rectangle
}

func stationWorkspaceLayoutFor(panel rectangle) stationWorkspaceLayout {
	u := min(panel.width/1080, panel.height/690)
	headerH, footerH := 74*u, 76*u
	header := rectangle{x: panel.x, y: panel.y, width: panel.width, height: headerH}
	footer := rectangle{x: panel.x, y: panel.y + panel.height - footerH, width: panel.width, height: footerH}
	closeSize := 42 * u
	close := rectangle{x: panel.x + panel.width - closeSize - 16*u, y: panel.y + 16*u, width: closeSize, height: closeSize}
	creditsWidth := 218 * u
	navWidth := min(212*u, panel.width*.28)
	contentX := panel.x + 24*u + navWidth + 20*u
	layout := stationWorkspaceLayout{
		Panel:   panel,
		Header:  header,
		Close:   close,
		Credits: rectangle{x: close.x - creditsWidth - 12*u, y: panel.y + 14*u, width: creditsWidth, height: 46 * u},
		Content: rectangle{x: contentX, y: panel.y + headerH, width: panel.x + panel.width - 24*u - contentX, height: panel.height - headerH - footerH},
		Footer:  footer,
		Undock:  rectangle{x: panel.x + panel.width - 220*u, y: footer.y + 13*u, width: 196 * u, height: 50 * u},
	}
	for i := range stationTabs {
		layout.Nav = append(layout.Nav, rectangle{x: panel.x + 24*u, y: panel.y + headerH + 8*u + float32(i)*56*u, width: navWidth, height: 46 * u})
	}
	return layout
}

func (g *game) drawStation(screen *ebiten.Image, r rectangle, p uiPalette) {
	g.drawConnectedGalleryStation(screen, r, p)
}

func (g *game) drawReturnSummary(screen *ebiten.Image, r rectangle, p uiPalette) {
	g.drawConnectedGalleryReturn(screen, r, p)
}

func (g *game) drawProfileOverlay(screen *ebiten.Image, r rectangle, p uiPalette) {
	g.drawConnectedGalleryProfileOverlay(screen, r, p)
}

func stationCloseRect(r rectangle) rectangle {
	return stationWorkspaceLayoutFor(r).Close
}

func stationBodyRect(r rectangle) rectangle {
	return stationWorkspaceLayoutFor(r).Content
}

func stationLeaderboardControl(area rectangle, u float32) rectangle {
	return rectangle{area.x, area.y, min(760*u, area.width), 40 * u}
}

func stationLeaderboardCategoryRects(area rectangle, u float32) []rectangle {
	control := stationLeaderboardControl(area, u)
	width := control.width / float32(len(leaderboardCategories))
	result := make([]rectangle, len(leaderboardCategories))
	for i := range result {
		result[i] = rectangle{control.x + float32(i)*width, control.y, width, control.height}
	}
	return result
}

func (g *game) handleStationClick(x, y float32, l interfaceLayout) error {
	r := l.Station
	workspace := stationWorkspaceLayoutFor(r)
	if !r.contains(x, y) || stationCloseRect(r).contains(x, y) || workspace.Undock.contains(x, y) {
		g.stationOpen = false
		return nil
	}
	for index, tab := range workspace.Nav {
		if !tab.contains(x, y) {
			continue
		}
		g.stationTab = index
		if index == 2 && g.session != nil {
			return g.session.GetLeaderboard(context.Background(), g.leaderboardCategory, "", 2)
		}
		return nil
	}

	body := stationBodyRect(r)
	switch g.stationTab {
	case 0:
		ships := sortedHangarShips(g.content.ships)
		if len(ships) == 0 {
			return nil
		}
		u := stationContentScale(body)
		hangar := stationHangarLayoutFor(body, len(ships), u)
		start := stationHangarWindowStart(len(ships), hangar.Capacity, g.stationShipIndex)
		visible := min(hangar.Capacity, len(ships)-start)
		for visibleIndex, row := range stationHangarRows(hangar.Rows, visible, u) {
			if row.contains(x, y) {
				index := start + visibleIndex
				g.stationShipIndex = index
				g.stationShipCursorID = ships[index].ID
				return nil
			}
		}
		primary, insurance := stationHangarActionRects(hangar, u)
		if insurance.contains(x, y) {
			ship := ships[min(max(0, g.stationShipIndex), len(ships)-1)]
			_, enabled := g.insuranceAction(ship, gamecontent.InsuranceCost(contentShip(ship)))
			if enabled && g.session != nil {
				g.insuranceResult = nil
				return g.session.BuyInsurance(context.Background(), ship.ID)
			}
			return nil
		}
		if primary.contains(x, y) {
			ship := ships[min(max(0, g.stationShipIndex), len(ships)-1)]
			_, enabled, purchase := g.hangarAction(ship)
			if !enabled || g.session == nil {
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
	case 2:
		u := stationContentScale(body)
		for index, bounds := range stationLeaderboardCategoryRects(body, u) {
			if !bounds.contains(x, y) {
				continue
			}
			g.leaderboardCategory = leaderboardCategories[index]
			g.leaderboard = nil
			if g.session != nil {
				return g.session.GetLeaderboard(context.Background(), g.leaderboardCategory, "", 2)
			}
			return nil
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

func stationContentScale(r rectangle) float32 {
	return min(r.width/800, r.height/540)
}

func contains(values []string, want string) bool {
	for _, value := range values {
		if value == want {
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
	for _, value := range g.content.resources {
		if value.ID == id {
			return value, true
		}
	}
	return session.ResourceDefinition{}, false
}

func (g *game) ship(id string) (session.ShipDefinition, bool) {
	for _, value := range g.content.ships {
		if value.ID == id {
			return value, true
		}
	}
	return session.ShipDefinition{ID: id, Name: "Unknown ship", Visual: "missing"}, false
}

func (g *game) achievement(id string) (session.AchievementDefinition, bool) {
	for _, value := range g.content.achievements {
		if value.ID == id {
			return value, true
		}
	}
	return session.AchievementDefinition{ID: id, Name: id}, false
}

func (g *game) ownedShip(id string) *spaceminerpb.OwnedShip {
	if g.station == nil {
		return nil
	}
	for _, value := range g.station.OwnedShips {
		if value.ShipId == id {
			return value
		}
	}
	return nil
}
