package uiprototype

import "testing"

func TestOpenStationWorkspaceShowsSellOfferBeforeHome(t *testing.T) {
	state := NewExpeditionState(ExpeditionDocked)
	if !state.OpenStationWorkspace() || state.Phase != StationPhaseSell {
		t.Fatalf("docked hold = phase %v, want sell offer first", state.Phase)
	}
	if !state.DeferSelling() || state.Phase != StationPhaseHangar {
		t.Fatalf("deferred sale = phase %v, want hangar", state.Phase)
	}
}

func TestEmptyHoldSkipsStraightToHangar(t *testing.T) {
	state := ExpeditionState{Docked: true}
	if !state.OpenStationWorkspace() || state.Phase != StationPhaseHangar {
		t.Fatalf("empty hold = phase %v, want straight to hangar", state.Phase)
	}
	if state.OpenStationWorkspace() {
		t.Fatal("opening an open workspace succeeded")
	}
	if !state.Docked {
		t.Fatal("opening the station undocked the ship")
	}
}

func TestNotDockedCannotOpenStationWorkspace(t *testing.T) {
	state := NewExpeditionState(ExpeditionStationNearby)
	if state.OpenStationWorkspace() || state.Workspace == ExpeditionWorkspaceStation {
		t.Fatal("station opened without docking confirmation")
	}
}

func TestSellCargoConvertsWholeManifestOnce(t *testing.T) {
	state := NewExpeditionState(ExpeditionDocked)
	credits, score := state.Credits, state.LifetimeScore
	total := cargoManifestValue(state.CargoItems)
	if !state.OpenStationWorkspace() || !state.SellCargo() {
		t.Fatal("selling the offered manifest failed")
	}
	if state.Credits != credits+total || state.LifetimeScore != score+total {
		t.Fatalf("sale bookkeeping = credits %d score %d, want +%d each", state.Credits, state.LifetimeScore, total)
	}
	if len(state.CargoItems) != 0 || state.Cargo != 0 {
		t.Fatalf("hold kept contents after selling = %d CU", state.Cargo)
	}
	if state.LastSale.Credits != total || state.LastSale.ScoreGained != total {
		t.Fatalf("sale record = %+v, want %d each", state.LastSale, total)
	}
	discovered := state.LastSale.DiscoveryNames()
	if discovered != "Emberstone" {
		t.Fatalf("discovery names = %q, want Emberstone", discovered)
	}
	if !state.DismissSaleSummary() || state.Phase != StationPhaseHangar {
		t.Fatalf("summary continue = phase %v, want hangar", state.Phase)
	}
	if state.SellCargo() {
		t.Fatal("sold the empty manifest twice")
	}
}

func TestShipInspectionIsSeparateFromFlightChoice(t *testing.T) {
	state := NewExpeditionState(ExpeditionDocked)
	state.OpenStationWorkspace()
	state.DeferSelling()
	if !state.InspectShip("spider") || state.inspectedShip().ID != "spider" {
		t.Fatal("locked hull cannot be inspected")
	}
	if state.selectedShip().Selected && state.selectedShip().ID == "spider" {
		t.Fatal("inspecting a locked hull selected it for flight")
	}
	if state.SelectShip("spider") {
		t.Fatal("selected a locked hull for flight")
	}
	if !state.SelectShip("bee") || state.inspectedShip().ID != "bee" || !state.selectedShip().Selected {
		t.Fatalf("selection = inspect %q current %v", state.InspectID, state.selectedShip().Name)
	}
	if !state.InspectShip("whale") || state.selectedShip().Name != "Bee" {
		t.Fatal("inspecting another hull changed the flight choice")
	}
}

func TestPurchaseAndInsuranceBookkeeping(t *testing.T) {
	state := NewExpeditionState(ExpeditionDocked)
	state.OpenStationWorkspace()
	state.DeferSelling()
	whalePrice := 42000
	if state.PurchaseShip("whale") {
		t.Fatal("purchased without enough credits")
	}
	poor := state
	poor.Credits = whalePrice
	if !poor.PurchaseShip("whale") {
		t.Fatal("eligible purchase failed")
	}
	if poor.Credits != 0 || !poor.selectedShip().Owned || poor.selectedShip().Name != "Whale" {
		t.Fatalf("purchase = credits %d current %v", poor.Credits, poor.selectedShip())
	}
	if !poor.selectedShip().Insured {
		t.Fatal("one-time included insurance missing after purchase")
	}
	turtle := NewExpeditionState(ExpeditionDocked)
	turtle.OpenStationWorkspace()
	turtle.DeferSelling()
	cost := turtle.Fleet[2].InsuranceCost()
	before := turtle.Credits
	if !turtle.InsureShip("turtle") {
		t.Fatal("insurable hull refused insurance")
	}
	if turtle.Credits != before-cost || !turtle.Fleet[2].Insured {
		t.Fatalf("insurance = credits %d insured %v", turtle.Credits, turtle.Fleet[2].Insured)
	}
	if turtle.InsureShip("turtle") {
		t.Fatal("bought a second policy while one is active")
	}
	spider := NewExpeditionState(ExpeditionDocked)
	if spider.InsureShip("spider") {
		t.Fatal("insured a never-insurable hull")
	}
}

func TestFormatCreditsGroupsThousandsWithPlainCommas(t *testing.T) {
	tests := []struct {
		value int
		want  string
	}{
		{0, "0"},
		{-1204, "-1,204"},
		{184220, "184,220"},
		{2250, "2,250"},
	}
	for _, test := range tests {
		if got := formatCredits(test.value); got != test.want {
			t.Fatalf("formatCredits(%d) = %q, want %q", test.value, got, test.want)
		}
	}
}

func TestWrapLinesPrefersWordBoundariesWithinLimit(t *testing.T) {
	measure := func(value string) float32 { return float32(len(value)) }
	tests := []struct {
		name  string
		value string
		want  []string
	}{
		{name: "fits on one line", value: "short", want: []string{"short"}},
		{name: "breaks at words", value: "aaa bbb ccc ddd", want: []string{"aaa bbb", "ccc ddd"}},
		{name: "long word keeps its own line", value: "aaaaaaaaaaaaaaaaaa bbb", want: []string{"aaaaaaaaaaaaaaaaaa", "bbb"}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got := wrapLines(measure, test.value, 7, 2)
			if len(got) != len(test.want) {
				t.Fatalf("lines = %q, want %q", got, test.want)
			}
			for i := range got {
				if got[i] != test.want[i] {
					t.Fatalf("lines = %q, want %q", got, test.want)
				}
			}
		})
	}
}

func TestWrapJoinedItemsNeverExceedsWidth(t *testing.T) {
	measure := func(value string) float32 { return float32(len([]rune(value))) }
	lines := wrapJoinedItems(measure, []string{
		"41 expeditions",
		"96,400 GU travelled",
		"214 resources mined",
		"3 discoveries made",
	}, " · ", 38, 2)
	if len(lines) != 2 {
		t.Fatalf("lines = %q, want two bounded rows", lines)
	}
	for _, line := range lines {
		if width := measure(line); width > 38 {
			t.Fatalf("line %q width %.0f exceeds 38", line, width)
		}
	}
	if lines[0] != "41 expeditions · 96,400 GU travelled" {
		t.Fatalf("first line = %q", lines[0])
	}
}
