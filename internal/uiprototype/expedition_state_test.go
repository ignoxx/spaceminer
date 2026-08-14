package uiprototype

import "testing"

func TestExpeditionScenariosAreDeterministicAndDistinct(t *testing.T) {
	tests := []struct {
		scenario       ExpeditionScenario
		targeted       bool
		intent, active bool
		danger         bool
		stationAction  ExpeditionStationAction
	}{
		{scenario: ExpeditionNormal},
		{scenario: ExpeditionTargeted, targeted: true},
		{scenario: ExpeditionMining, targeted: true, intent: true, active: true},
		{scenario: ExpeditionDanger, targeted: true, intent: true, active: true, danger: true},
		{scenario: ExpeditionStationNearby, stationAction: ExpeditionStationActionReturn},
		{scenario: ExpeditionDocked, stationAction: ExpeditionStationActionEnter},
	}

	for _, test := range tests {
		t.Run(string(test.scenario), func(t *testing.T) {
			state := NewExpeditionState(test.scenario)
			if got := state.Target != nil; got != test.targeted {
				t.Fatalf("targeted = %v, want %v", got, test.targeted)
			}
			if state.MiningIntent != test.intent || state.MiningActive != test.active {
				t.Fatalf("mining = intent %v active %v, want intent %v active %v", state.MiningIntent, state.MiningActive, test.intent, test.active)
			}
			if got := state.Hull < state.HullCapacity*.25 && state.Radiation > 75; got != test.danger {
				t.Fatalf("danger = %v, want %v", got, test.danger)
			}
			if action := state.StationAction(); action != test.stationAction {
				t.Fatalf("station action = %q, want %q", action, test.stationAction)
			}

			again := NewExpeditionState(test.scenario)
			if again.Energy != state.Energy || again.Cargo != state.Cargo || again.Hull != state.Hull || again.Radiation != state.Radiation {
				t.Fatalf("scenario changed between constructions: first=%+v second=%+v", state, again)
			}
		})
	}
}

func TestSelectingAnotherTargetClearsMiningIntent(t *testing.T) {
	state := NewExpeditionState(ExpeditionMining)
	original := *state.Target
	if state.SelectTarget(original, 90, 100) {
		t.Fatal("selecting the current target reported a change")
	}
	if !state.MiningIntent || !state.MiningActive {
		t.Fatal("selecting the current target cleared mining")
	}

	next := ExpeditionTarget{ID: "asteroid-iron-04", Name: "Iron bloom", Family: "Ferric"}
	if !state.SelectTarget(next, 90, 100) {
		t.Fatal("selecting another target did not report a change")
	}
	if state.Target == nil || state.Target.ID != next.ID || state.MiningIntent || state.MiningActive || state.TargetInRange {
		t.Fatalf("new target transition = %+v", state)
	}
	if state.AsteroidHP != 90 || state.AsteroidMaxHP != 100 {
		t.Fatalf("new asteroid HP = %.0f/%.0f, want 90/100", state.AsteroidHP, state.AsteroidMaxHP)
	}
}

func TestMouseMiningToggleArmsOutOfRangeAndAutoResumes(t *testing.T) {
	state := NewExpeditionState(ExpeditionTargeted)
	state.SetTargetInRange(false)

	if !state.ToggleMining() {
		t.Fatal("Mine did not arm the selected asteroid")
	}
	if !state.MiningIntent || state.MiningActive || state.MiningActionLabel() != "Stop" {
		t.Fatalf("armed out of range = intent %v active %v label %q", state.MiningIntent, state.MiningActive, state.MiningActionLabel())
	}

	state.SetTargetInRange(true)
	if !state.MiningIntent || !state.MiningActive {
		t.Fatalf("range re-entry did not resume mining: %+v", state)
	}
	if !state.ToggleMining() || state.MiningIntent || state.MiningActive || state.MiningActionLabel() != "Mine" {
		t.Fatalf("Stop did not cancel mining: %+v", state)
	}
}

func TestMiningProgressPausesForEnergyAndCargoAndEndsOnDepletion(t *testing.T) {
	state := NewExpeditionState(ExpeditionMining)

	state.ApplyMiningProgress(ExpeditionMiningProgress{AsteroidHP: 150, Energy: 0, Cargo: 14})
	if !state.MiningIntent || state.MiningActive {
		t.Fatalf("empty energy should pause and preserve intent: %+v", state)
	}
	state.ApplyMiningProgress(ExpeditionMiningProgress{AsteroidHP: 150, Energy: 25, Cargo: 14})
	if !state.MiningActive {
		t.Fatal("valid progress snapshot did not resume armed mining")
	}

	state.ApplyMiningProgress(ExpeditionMiningProgress{AsteroidHP: 120, Energy: 20, Cargo: state.CargoCapacity})
	if !state.MiningIntent || state.MiningActive {
		t.Fatalf("full cargo should pause and preserve intent: %+v", state)
	}
	state.ApplyMiningProgress(ExpeditionMiningProgress{AsteroidHP: 120, Energy: 20, Cargo: state.CargoCapacity - 1})
	if !state.MiningActive {
		t.Fatal("valid cargo snapshot did not resume armed mining")
	}

	state.ApplyMiningProgress(ExpeditionMiningProgress{AsteroidHP: 0, Energy: 18, Cargo: state.CargoCapacity})
	if state.AsteroidHP != 0 || state.MiningIntent || state.MiningActive {
		t.Fatalf("depletion did not end mining: %+v", state)
	}
}

func TestStationWorkspaceCannotOpenUntilDocked(t *testing.T) {
	state := NewExpeditionState(ExpeditionNormal)
	if state.ActivateStationAction() || state.Workspace != ExpeditionWorkspaceNone {
		t.Fatal("station action was available away from the station")
	}

	state = NewExpeditionState(ExpeditionStationNearby)
	if !state.ActivateStationAction() || !state.Returning || state.Workspace != ExpeditionWorkspaceNone {
		t.Fatalf("nearby action did not begin return without opening station: %+v", state)
	}
	if state.ActivateStationAction() {
		t.Fatal("returning exposed a second station action")
	}

	state.ConfirmDocked()
	if !state.Docked || state.Returning || state.StationAction() != ExpeditionStationActionEnter {
		t.Fatalf("docking transition = %+v", state)
	}
	if !state.ActivateStationAction() || state.Workspace != ExpeditionWorkspaceStation {
		t.Fatalf("docked Enter did not open station workspace: %+v", state)
	}
	if !state.CloseWorkspace() || state.Workspace != ExpeditionWorkspaceNone || !state.Docked {
		t.Fatalf("closing workspace changed docking state: %+v", state)
	}

	state.Undock()
	if state.Docked || state.StationNearby || state.StationAction() != ExpeditionStationActionNone {
		t.Fatalf("undock transition = %+v", state)
	}
}

func TestExpeditionStateClampsPresentationUpdates(t *testing.T) {
	state := NewExpeditionState(ExpeditionMining)
	state.ApplyMiningProgress(ExpeditionMiningProgress{AsteroidHP: 999, Energy: 999, Cargo: 999})
	if state.AsteroidHP != state.AsteroidMaxHP || state.Energy != state.EnergyCapacity || state.Cargo != state.CargoCapacity {
		t.Fatalf("upper clamp = %+v", state)
	}

	state.ApplyMiningProgress(ExpeditionMiningProgress{AsteroidHP: -1, Energy: -1, Cargo: -1})
	if state.AsteroidHP != 0 || state.Energy != 0 || state.Cargo != 0 {
		t.Fatalf("lower clamp = %+v", state)
	}
}
