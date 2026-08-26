package uiprototype

// ExpeditionScenario identifies a deterministic offline state used to review
// the expedition interface. It is presentation data only; authoritative game
// state and gameplay rules remain outside this package.
type ExpeditionScenario string

const (
	ExpeditionNormal        ExpeditionScenario = "normal"
	ExpeditionTargeted      ExpeditionScenario = "targeted"
	ExpeditionMining        ExpeditionScenario = "mining"
	ExpeditionDanger        ExpeditionScenario = "danger"
	ExpeditionStationNearby ExpeditionScenario = "station-nearby"
	ExpeditionDocked        ExpeditionScenario = "docked"
)

// ExpeditionWorkspace is the blocking workspace currently shown over the
// expedition. The empty value keeps the player in the world view.
type ExpeditionWorkspace string

const (
	ExpeditionWorkspaceNone    ExpeditionWorkspace = ""
	ExpeditionWorkspaceStation ExpeditionWorkspace = "station"
)

// ExpeditionStationAction is the single contextual station action available
// to a mouse-only player in the current state.
type ExpeditionStationAction string

const (
	ExpeditionStationActionNone   ExpeditionStationAction = ""
	ExpeditionStationActionReturn ExpeditionStationAction = "return"
	ExpeditionStationActionEnter  ExpeditionStationAction = "enter"
)

// ExpeditionTarget contains only the identity needed by the offline UI. Its
// material state is kept on ExpeditionState so progress can be updated without
// replacing the selected target.
type ExpeditionTarget struct {
	ID     string
	Name   string
	Family string
}

// ExpeditionMiningProgress is an already-decided presentation update. The
// prototype deliberately does not calculate mining speed, loot, or any other
// authoritative gameplay result.
type ExpeditionMiningProgress struct {
	AsteroidHP float64
	Energy     float64
	Cargo      int
}

// ExpeditionState is the complete, deterministic player state needed by the
// offline expedition prototype. Mutating methods preserve the distinction
// between requested mining intent and currently valid mining activity.
type ExpeditionState struct {
	Target         *ExpeditionTarget
	MiningIntent   bool
	MiningActive   bool
	TargetInRange  bool
	AsteroidHP     float64
	AsteroidMaxHP  float64
	Energy         float64
	EnergyCapacity float64
	Cargo          int
	CargoCapacity  int
	Hull           float64
	HullCapacity   float64
	Radiation      float64
	StationNearby  bool
	Returning      bool
	RouteLabel     string
	Docked         bool
	Workspace      ExpeditionWorkspace
	Phase          StationPhase

	Credits       int
	LifetimeScore int
	CargoItems    []StationCargoItem
	LastSale      StationSaleRecord
	Fleet         []StationShip
	RankView      int
	InspectID     string
}

// NewExpeditionState returns representative fake data for one review scenario.
// Unknown scenarios intentionally fall back to the calm normal state.
// The account's fleet, credits, and lifetime score are the same across every
// scenario; only the haul a given review scenario carries home differs.
func NewExpeditionState(scenario ExpeditionScenario) ExpeditionState {
	state := ExpeditionState{
		Energy:         78,
		EnergyCapacity: 100,
		Cargo:          6,
		CargoCapacity:  24,
		Hull:           96,
		HullCapacity:   100,
		Radiation:      4,

		Credits:       18420,
		LifetimeScore: 184220,
		Fleet:         sampleStationFleet(),
	}
	target := ExpeditionTarget{ID: "asteroid-crystal-17", Name: "Crystal shard", Family: "Vesper crystal"}

	switch scenario {
	case ExpeditionTargeted:
		state.Target = copyExpeditionTarget(target)
		state.TargetInRange = true
		state.AsteroidHP, state.AsteroidMaxHP = 248, 300
	case ExpeditionMining:
		state.Target = copyExpeditionTarget(target)
		state.TargetInRange = true
		state.AsteroidHP, state.AsteroidMaxHP = 184, 300
		state.Energy = 61
		state.Cargo = 12
		state.MiningIntent = true
		state.MiningActive = true
	case ExpeditionDanger:
		state.Target = copyExpeditionTarget(target)
		state.TargetInRange = true
		state.AsteroidHP, state.AsteroidMaxHP = 76, 300
		state.Energy = 11
		state.Cargo = 22
		state.Hull = 18
		state.Radiation = 91
		state.MiningIntent = true
		state.MiningActive = true
	case ExpeditionStationNearby:
		state.Energy = 43
		state.Cargo = 18
		state.CargoItems = dockedCargoManifest()
		state.Hull = 82
		state.Radiation = 0
		state.StationNearby = true
	case ExpeditionDocked:
		state.Energy = 43
		state.Cargo = 18
		state.CargoItems = dockedCargoManifest()
		state.Hull = 82
		state.Radiation = 0
		state.StationNearby = true
		state.Docked = true
	}

	return state
}

// SelectTarget changes the selected asteroid. Matching ADR-0025, selecting a
// different target clears mining intent instead of silently mining the new one.
// Selecting the same target is a no-op and preserves the current intent.
func (s *ExpeditionState) SelectTarget(target ExpeditionTarget, hp, maxHP float64) bool {
	if target.ID == "" {
		return s.ClearTarget()
	}
	if s.Target != nil && s.Target.ID == target.ID {
		return false
	}

	s.Target = copyExpeditionTarget(target)
	s.TargetInRange = false
	s.AsteroidMaxHP = max(0, maxHP)
	s.AsteroidHP = clamp(hp, 0, s.AsteroidMaxHP)
	s.MiningIntent = false
	s.MiningActive = false
	return true
}

// ClearTarget removes the target and any mining request attached to it.
func (s *ExpeditionState) ClearTarget() bool {
	if s.Target == nil && !s.MiningIntent && !s.MiningActive {
		return false
	}
	s.Target = nil
	s.TargetInRange = false
	s.AsteroidHP = 0
	s.AsteroidMaxHP = 0
	s.MiningIntent = false
	s.MiningActive = false
	return true
}

// ToggleMining is the mouse action behind the contextual Mine/Stop control.
// An out-of-range target can be armed: intent becomes true immediately and the
// active laser resumes automatically when SetTargetInRange reports re-entry.
func (s *ExpeditionState) ToggleMining() bool {
	if s.MiningIntent {
		s.MiningIntent = false
		s.MiningActive = false
		return true
	}
	if s.Target == nil || s.AsteroidHP <= 0 || s.Docked || s.Returning {
		return false
	}

	s.MiningIntent = true
	s.reconcileMiningActivity()
	return true
}

// MiningActionLabel gives the contextual mouse control its unambiguous label.
func (s ExpeditionState) MiningActionLabel() string {
	if s.MiningIntent {
		return "Stop"
	}
	return "Mine"
}

// SetTargetInRange applies the presentation's latest range observation. Mining
// intent survives range loss and can therefore resume on re-entry (ADR-0025).
func (s *ExpeditionState) SetTargetInRange(inRange bool) {
	s.TargetInRange = inRange && s.Target != nil
	s.reconcileMiningActivity()
}

// ApplyMiningProgress applies values already produced by the deterministic
// prototype scenario. It does not calculate rewards or rates. Empty energy and
// full cargo pause activity while preserving intent; depletion ends the request.
func (s *ExpeditionState) ApplyMiningProgress(progress ExpeditionMiningProgress) {
	s.AsteroidHP = clamp(progress.AsteroidHP, 0, s.AsteroidMaxHP)
	s.Energy = clamp(progress.Energy, 0, s.EnergyCapacity)
	s.Cargo = clampInt(progress.Cargo, 0, s.CargoCapacity)
	if s.Target != nil && s.AsteroidHP <= 0 {
		s.MiningIntent = false
		s.MiningActive = false
		return
	}
	s.reconcileMiningActivity()
}

// StationAction returns the one station action that should be rendered. While
// a return is underway, no second action is offered.
func (s ExpeditionState) StationAction() ExpeditionStationAction {
	if s.Workspace != ExpeditionWorkspaceNone || s.Returning {
		return ExpeditionStationActionNone
	}
	if s.Docked {
		return ExpeditionStationActionEnter
	}
	if s.StationNearby {
		return ExpeditionStationActionReturn
	}
	return ExpeditionStationActionNone
}

// ActivateStationAction handles the contextual world action. A nearby ship may
// request a return, but the station workspace cannot open until docking has
// been confirmed.
func (s *ExpeditionState) ActivateStationAction() bool {
	switch s.StationAction() {
	case ExpeditionStationActionReturn:
		s.Returning = true
		s.MiningIntent = false
		s.MiningActive = false
		return true
	case ExpeditionStationActionEnter:
		return s.OpenStationWorkspace()
	default:
		return false
	}
}

// ConfirmDocked applies the authoritative-looking end of the offline return
// flow. Entering the station remains a separate mouse action.
func (s *ExpeditionState) ConfirmDocked() {
	s.Returning = false
	s.RouteLabel = ""
	s.Docked = true
	s.StationNearby = true
	if len(s.CargoItems) == 0 && s.Cargo > 0 {
		s.CargoItems = dockedCargoManifest()
	}
	s.ClearTarget()
}

// CloseWorkspace returns to the docked world view.
func (s *ExpeditionState) CloseWorkspace() bool {
	if s.Workspace == ExpeditionWorkspaceNone {
		return false
	}
	s.Workspace = ExpeditionWorkspaceNone
	s.Phase = StationPhaseNone
	return true
}

// Undock restores expedition interaction after leaving the station.
func (s *ExpeditionState) Undock() {
	s.Workspace = ExpeditionWorkspaceNone
	s.Phase = StationPhaseNone
	s.Docked = false
	s.Returning = false
	s.RouteLabel = ""
	s.StationNearby = false
}

func (s *ExpeditionState) reconcileMiningActivity() {
	s.MiningActive = s.MiningIntent && s.Target != nil && s.TargetInRange &&
		s.AsteroidHP > 0 && s.Energy > 0 && s.Cargo < s.CargoCapacity &&
		!s.Returning && !s.Docked
}

func copyExpeditionTarget(target ExpeditionTarget) *ExpeditionTarget {
	copy := target
	return &copy
}

func clamp(value, minimum, maximum float64) float64 {
	if maximum < minimum {
		return minimum
	}
	if value < minimum {
		return minimum
	}
	if value > maximum {
		return maximum
	}
	return value
}

func clampInt(value, minimum, maximum int) int {
	if maximum < minimum {
		return minimum
	}
	if value < minimum {
		return minimum
	}
	if value > maximum {
		return maximum
	}
	return value
}
