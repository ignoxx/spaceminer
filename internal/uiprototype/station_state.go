package uiprototype

import "github.com/dustin/go-humanize"

// StationPhase identifies which station surface is frontmost while a ship is
// docked. Selling returned cargo always comes before the station home views,
// because converting a haul is the reason an expedition ends here.
type StationPhase uint8

const (
	StationPhaseNone StationPhase = iota
	StationPhaseSell
	StationPhaseSold
	StationPhaseHangar
	StationPhaseProfile
	StationPhaseRanks
)

// StationCargoItem is one manifest line of returned cargo. Prices are authored
// presentation data; the authoritative market stays outside this prototype.
type StationCargoItem struct {
	Name      string
	Family    string
	Quantity  int
	UnitPrice int
	Rare      bool
	Discovery bool
}

// StationSaleRecord preserves what the last sale celebrated so the summary
// screen can render without recomputing rewards.
type StationSaleRecord struct {
	Credits        int
	ScoreGained    int
	NewDiscoveries []string
}

func (record StationSaleRecord) DiscoveryNames() string {
	if len(record.NewDiscoveries) == 0 {
		return ""
	}
	names := ""
	for i, name := range record.NewDiscoveries {
		if i > 0 {
			names += ", "
		}
		names += name
	}
	return names
}

type insuranceCategory uint8

const (
	insuranceNever insuranceCategory = iota
	insuranceOneTime
	insuranceUnlimited
)

// StationShip is one hangar entry. Statistics are normalized presentation
// values; the simulation owns real numbers elsewhere.
type StationShip struct {
	ID          string
	Name        string
	Role        string
	Description string
	Owned       bool
	Selected    bool
	Price       int
	Requirement string
	Category    insuranceCategory
	Insured     bool
	Stats       [8]float32
	History     [4]string
}

func (ship StationShip) InsuranceLabel() string {
	switch {
	case ship.Insured && ship.Category == insuranceUnlimited:
		return "UNLIMITED INSURANCE"
	case ship.Insured:
		return "INSURED · ONE RECOVERY"
	case ship.Category == insuranceNever:
		return "CANNOT BE INSURED"
	default:
		return "NO ACTIVE INSURANCE"
	}
}

func (ship StationShip) Insurable() bool {
	return ship.Owned && !ship.Insured && ship.Category != insuranceNever
}

func (ship StationShip) InsuranceCost() int {
	return ship.Price * 12 / 100
}

var stationStatLabels = [8]string{"Speed", "Cargo", "Battery", "Regen", "Mining speed", "Mining range", "Drill strength", "Radiation res."}

func sampleStationFleet() []StationShip {
	return []StationShip{
		{
			ID: "falcon", Name: "Wayfarer", Role: "Exploration",
			Description: "Built to reach quiet places first. A light hull, a generous battery, and sensors tuned for the unknown.",
			Owned:       true, Selected: true, Price: 24000, Category: insuranceOneTime, Insured: true,
			Stats:   [8]float32{.88, .35, .62, .58, .30, .42, .25, .78},
			History: [4]string{"41 expeditions", "96,400 GU travelled", "214 resources mined", "3 discoveries made"},
		},
		{
			ID: "bee", Name: "Bee", Role: "Rapid mining",
			Description: "A restless extractor. Weak armour, endless appetite: the Bee empties soft asteroids before others arrive.",
			Owned:       true, Price: 31000, Category: insuranceUnlimited, Insured: true,
			Stats:   [8]float32{.64, .45, .48, .82, .90, .38, .55, .40},
			History: [4]string{"27 expeditions", "51,900 GU travelled", "480 resources mined", "1 discovery made"},
		},
		{
			ID: "turtle", Name: "Turtle", Role: "Survivability",
			Description: "Slow, stubborn, and almost impossible to kill. The Turtle shrugs off radiation that ends other ships.",
			Owned:       true, Price: 34000, Category: insuranceOneTime,
			Stats:   [8]float32{.34, .55, .70, .44, .52, .46, .68, .92},
			History: [4]string{"12 expeditions", "28,700 GU travelled", "166 resources mined", "0 discoveries made"},
		},
		{
			ID: "whale", Name: "Whale", Role: "Cargo hauling",
			Description: "A patient giant for serious hauls. Everything about the Whale is built around one more full hold.",
			Price:       42000, Requirement: "Achievement · Largest haul",
			Category: insuranceOneTime,
			Stats:    [8]float32{.30, .98, .66, .50, .44, .40, .48, .60},
		},
		{
			ID: "spider", Name: "Spider", Role: "Long mining range",
			Description: "Mines from absurd distances, quietly, from safety. Patience is the Spider's weapon and its luxury.",
			Price:       68000, Requirement: "Achievement · Deeper reach",
			Category: insuranceNever,
			Stats:    [8]float32{.52, .40, .58, .60, .66, .95, .74, .55},
		},
	}
}

type StationRankRow struct {
	Name  string
	Value string
	Self  bool
}

var stationRankCategories = []string{"Lifetime score", "Discoveries", "Ships", "Furthest expedition", "Largest haul"}

func stationRankRows(category int) []StationRankRow {
	switch category % len(stationRankCategories) {
	case 0:
		return []StationRankRow{
			{Name: "Ivo Kell", Value: "512,400"}, {Name: "Anya Rehm", Value: "447,150"}, {Name: "Dorian Vale", Value: "301,880"},
			{Name: "Mara Voss", Value: "184,220", Self: true}, {Name: "Petra Sunn", Value: "151,020"}, {Name: "Quinn Harlow", Value: "132,660"},
		}
	case 1:
		return []StationRankRow{
			{Name: "Anya Rehm", Value: "31"}, {Name: "Dorian Vale", Value: "24"}, {Name: "Mara Voss", Value: "14", Self: true},
			{Name: "Ivo Kell", Value: "12"}, {Name: "Petra Sunn", Value: "9"}, {Name: "Quinn Harlow", Value: "7"},
		}
	case 2:
		return []StationRankRow{
			{Name: "Ivo Kell", Value: "8"}, {Name: "Anya Rehm", Value: "6"}, {Name: "Dorian Vale", Value: "5"},
			{Name: "Mara Voss", Value: "3", Self: true}, {Name: "Quinn Harlow", Value: "3"}, {Name: "Petra Sunn", Value: "2"},
		}
	case 3:
		return []StationRankRow{
			{Name: "Dorian Vale", Value: "14,800 GU"}, {Name: "Anya Rehm", Value: "11,250 GU"}, {Name: "Mara Voss", Value: "8,400 GU", Self: true},
			{Name: "Quinn Harlow", Value: "7,900 GU"}, {Name: "Ivo Kell", Value: "6,300 GU"}, {Name: "Petra Sunn", Value: "5,450 GU"},
		}
	default:
		return []StationRankRow{
			{Name: "Ivo Kell", Value: "1,890 CU"}, {Name: "Mara Voss", Value: "1,204 CU", Self: true}, {Name: "Anya Rehm", Value: "1,110 CU"},
			{Name: "Dorian Vale", Value: "980 CU"}, {Name: "Petra Sunn", Value: "720 CU"}, {Name: "Quinn Harlow", Value: "640 CU"},
		}
	}
}

type StationProfile struct {
	Name           string
	Title          string
	CurrentShip    string
	Collection     string
	Exploration    string
	FavouriteBiome string
	Achievements   []string
}

func sampleStationProfile(fleet []StationShip) StationProfile {
	current := "—"
	for _, ship := range fleet {
		if ship.Selected {
			current = ship.Name
		}
	}
	return StationProfile{
		Name:           "Mara Voss",
		Title:          "Crystal Pioneer",
		CurrentShip:    current,
		Collection:     "Ships 3 / 12 · Discoveries 14 / 40",
		Exploration:    "Furthest expedition · Ember Drift, 8,400 GU",
		FavouriteBiome: "Vesper crystal fields",
		Achievements: []string{
			"First thousand · Sold 1,000 CR in one haul",
			"Full hold · Filled every cargo unit",
			"Quiet visitor · Entered the Silicate belt",
			"Deep diver · Mined past 7,000 GU",
			"Collector's eye · Found ten distinct resources",
		},
	}
}

// dockedCargoManifest is the representative haul the docked review scenario
// carries home. Emberstone doubles as the rare new discovery for the summary.
func dockedCargoManifest() []StationCargoItem {
	return []StationCargoItem{
		{Name: "Asterite", Family: "Vesper crystal", Quantity: 9, UnitPrice: 140},
		{Name: "Ferrite", Family: "Ferric drift", Quantity: 6, UnitPrice: 60},
		{Name: "Emberstone", Family: "Ember shelf", Quantity: 3, UnitPrice: 210, Rare: true, Discovery: true},
	}
}

func cargoManifestValue(items []StationCargoItem) int {
	total := 0
	for _, item := range items {
		total += item.Quantity * item.UnitPrice
	}
	return total
}

// OpenStationWorkspace enters the station. Returned cargo interrupts the way
// home with the sell window first; an empty hold goes straight to the hangar.
func (s *ExpeditionState) OpenStationWorkspace() bool {
	if !s.Docked || s.Workspace == ExpeditionWorkspaceStation {
		return false
	}
	s.Workspace = ExpeditionWorkspaceStation
	if len(s.CargoItems) > 0 {
		s.Phase = StationPhaseSell
	} else {
		s.Phase = StationPhaseHangar
	}
	return true
}

// SellCargo converts the whole manifest into credits and lifetime score. The
// sale record feeds the celebration summary that follows.
func (s *ExpeditionState) SellCargo() bool {
	if s.Workspace != ExpeditionWorkspaceStation || s.Phase != StationPhaseSell || len(s.CargoItems) == 0 {
		return false
	}
	earned := cargoManifestValue(s.CargoItems)
	discoveries := []string{}
	for _, item := range s.CargoItems {
		if item.Discovery {
			discoveries = append(discoveries, item.Name)
		}
	}
	s.LastSale = StationSaleRecord{Credits: earned, ScoreGained: earned, NewDiscoveries: discoveries}
	s.Credits += earned
	s.LifetimeScore += earned
	s.CargoItems = nil
	s.Cargo = 0
	s.Phase = StationPhaseSold
	return true
}

// DismissSaleSummary continues from the sale celebration into the hangar.
func (s *ExpeditionState) DismissSaleSummary() bool {
	if s.Workspace != ExpeditionWorkspaceStation || s.Phase != StationPhaseSold {
		return false
	}
	s.Phase = StationPhaseHangar
	return true
}

// DeferSelling skips the offer without losing the hold's contents.
func (s *ExpeditionState) DeferSelling() bool {
	if s.Workspace != ExpeditionWorkspaceStation || s.Phase != StationPhaseSell {
		return false
	}
	s.Phase = StationPhaseHangar
	return true
}

func (s *ExpeditionState) selectedShip() *StationShip {
	for i := range s.Fleet {
		if s.Fleet[i].Selected {
			return &s.Fleet[i]
		}
	}
	return nil
}

// inspectedShip is the fleet entry the hangar detail pane shows. It falls back
// to the current ship so the pane never renders empty.
func (s *ExpeditionState) inspectedShip() *StationShip {
	if s.InspectID != "" {
		for i := range s.Fleet {
			if s.Fleet[i].ID == s.InspectID {
				return &s.Fleet[i]
			}
		}
	}
	return s.selectedShip()
}

// InspectShip focuses any fleet entry, including locked hulls whose
// requirement and price need to be readable before purchase.
func (s *ExpeditionState) InspectShip(id string) bool {
	for i := range s.Fleet {
		if s.Fleet[i].ID == id {
			s.InspectID = id
			return true
		}
	}
	return false
}

// SelectShip makes an owned ship the departure choice for the next expedition.
func (s *ExpeditionState) SelectShip(id string) bool {
	if s.Workspace != ExpeditionWorkspaceStation {
		return false
	}
	found := -1
	for i := range s.Fleet {
		if s.Fleet[i].ID == id && s.Fleet[i].Owned {
			found = i
			break
		}
	}
	if found < 0 {
		return false
	}
	for i := range s.Fleet {
		s.Fleet[i].Selected = i == found
	}
	s.InspectID = id
	return true
}

// PurchaseShip pays an eligible unlock with credits and immediately adds the
// ship to the hangar with its included one-time insurance.
func (s *ExpeditionState) PurchaseShip(id string) bool {
	if s.Workspace != ExpeditionWorkspaceStation {
		return false
	}
	for i := range s.Fleet {
		ship := &s.Fleet[i]
		if ship.ID != id || ship.Owned || s.Credits < ship.Price {
			continue
		}
		s.Credits -= ship.Price
		ship.Owned = true
		ship.Insured = ship.Category == insuranceOneTime || ship.Category == insuranceUnlimited
		s.SelectShip(id)
		return true
	}
	return false
}

// InsureShip buys protection for one recovery at an authored share of the
// hull's price. Unlimited policies never need the purchase again.
func (s *ExpeditionState) InsureShip(id string) bool {
	if s.Workspace != ExpeditionWorkspaceStation {
		return false
	}
	for _, ship := range s.Fleet {
		if ship.ID != id {
			continue
		}
		cost := ship.InsuranceCost()
		if !ship.Insurable() || s.Credits < cost {
			return false
		}
		s.Credits -= cost
		for i := range s.Fleet {
			if s.Fleet[i].ID == id {
				s.Fleet[i].Insured = true
			}
		}
		return true
	}
	return false
}

// formatCredits groups thousands with plain commas; go-humanize is already in
// the module dependency list, so there is no reason to hand-roll digit loops.
func formatCredits(value int) string {
	return humanize.Comma(int64(value))
}
