package uiprototype

import "testing"

func TestExpeditionPointerOwnershipIsDecidedAtPressOrigin(t *testing.T) {
	a := New(1920, 1080, 0, 0)
	a.view = prototypeViewExpedition

	uiActivated := false
	a.buttons = append(a.buttons, hit{bounds: rect{10, 10, 40, 40}, action: func() { uiActivated = true }})
	a.handleExpeditionPointerPress(20, 20)
	if !uiActivated || a.gestureOwner != pointerOwnerUI || a.hasWorldDestination {
		t.Fatalf("action press = activated %v owner %v destination %v", uiActivated, a.gestureOwner, a.hasWorldDestination)
	}

	a.gestureOwner = pointerOwnerNone
	a.uiRegions = append(a.uiRegions, rect{60, 10, 40, 40})
	a.handleExpeditionPointerPress(70, 20)
	if a.gestureOwner != pointerOwnerUI || a.hasWorldDestination {
		t.Fatalf("passive UI press = owner %v destination %v", a.gestureOwner, a.hasWorldDestination)
	}

	a.gestureOwner = pointerOwnerNone
	entityActivated := false
	a.worldHits = append(a.worldHits, hit{bounds: rect{110, 10, 40, 40}, action: func() { entityActivated = true }})
	a.handleExpeditionPointerPress(120, 20)
	if !entityActivated || a.gestureOwner != pointerOwnerEntity || a.hasWorldDestination {
		t.Fatalf("entity press = activated %v owner %v destination %v", entityActivated, a.gestureOwner, a.hasWorldDestination)
	}

	a.gestureOwner = pointerOwnerNone
	a.handleExpeditionPointerPress(200, 200)
	if a.gestureOwner != pointerOwnerWorld || !a.hasWorldDestination || a.worldDestination != [2]float32{200, 200} {
		t.Fatalf("world press = owner %v destination %v set %v", a.gestureOwner, a.worldDestination, a.hasWorldDestination)
	}
}

func TestWorldOwnedDragCannotPressCrossedHUDControl(t *testing.T) {
	a := New(1920, 1080, 0, 0)
	a.pointerValid = true
	a.pointerX, a.pointerY = 25, 25
	a.pointerDown = true
	a.gestureOwner = pointerOwnerWorld

	state := a.pointerState(rect{10, 10, 40, 40}, false, false)
	if state.Hovered || state.Pressed {
		t.Fatalf("world-owned drag leaked into HUD state: %+v", state)
	}
}

func TestManualWorldAndEntityPressesInterruptStationRoute(t *testing.T) {
	tests := []struct {
		name   string
		entity bool
	}{
		{name: "empty world"},
		{name: "asteroid", entity: true},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			a := New(1920, 1080, 0, 0)
			a.view = prototypeViewExpedition
			a.expedition = NewExpeditionState(ExpeditionStationNearby)
			if !a.expedition.ActivateStationAction() || !a.expedition.Returning {
				t.Fatal("failed to establish Station route")
			}
			if test.entity {
				a.worldHits = append(a.worldHits, hit{bounds: rect{10, 10, 40, 40}, action: func() {}})
				a.handleExpeditionPointerPress(20, 20)
				if a.gestureOwner != pointerOwnerEntity {
					t.Fatalf("owner = %v, want entity", a.gestureOwner)
				}
			} else {
				a.handleExpeditionPointerPress(200, 200)
				if a.gestureOwner != pointerOwnerWorld {
					t.Fatalf("owner = %v, want world", a.gestureOwner)
				}
			}
			if a.expedition.Returning {
				t.Fatal("manual interaction left Station route active")
			}
		})
	}
}

func TestHUDPressDoesNotInterruptStationRoute(t *testing.T) {
	a := New(1920, 1080, 0, 0)
	a.view = prototypeViewExpedition
	a.expedition = NewExpeditionState(ExpeditionStationNearby)
	a.expedition.ActivateStationAction()
	a.uiRegions = append(a.uiRegions, rect{10, 10, 40, 40})
	a.handleExpeditionPointerPress(20, 20)
	if !a.expedition.Returning || a.gestureOwner != pointerOwnerUI {
		t.Fatalf("HUD press = returning %v owner %v", a.expedition.Returning, a.gestureOwner)
	}
}

func TestWorldPressDismissesRaisedSurfacesAndSteers(t *testing.T) {
	a := New(1920, 1080, 0, 0)
	a.view = prototypeViewExpedition
	a.expedition = NewExpeditionState(ExpeditionDocked)
	a.openStationEvidence(StationPhaseHangar)
	a.chatExpanded = true
	a.handleExpeditionPointerPress(200, 200)
	if a.expedition.Workspace != ExpeditionWorkspaceNone || a.expeditionOverlay != expeditionOverlayNone || a.chatExpanded {
		t.Fatalf("world press left surfaces open = workspace %v overlay %v chat %v", a.expedition.Workspace, a.expeditionOverlay, a.chatExpanded)
	}
	if !a.hasWorldDestination || a.worldDestination != [2]float32{200, 200} {
		t.Fatalf("dismissal press = destination %v set %v", a.worldDestination, a.hasWorldDestination)
	}
}

func TestPanelPressNeverSteersOrClosesStation(t *testing.T) {
	a := New(1920, 1080, 0, 0)
	a.view = prototypeViewExpedition
	a.expedition = NewExpeditionState(ExpeditionDocked)
	a.openStationEvidence(StationPhaseSell)
	layout := stationPanelLayout(a.outsideWidth, a.outsideHeight, a.expeditionUIScale())
	center := [2]int{int(layout.Panel.x + layout.Panel.w/2), int(layout.Panel.y + layout.Panel.h/2)}
	a.uiRegions = append(a.uiRegions, layout.Panel)
	a.handleExpeditionPointerPress(center[0], center[1])
	if a.gestureOwner != pointerOwnerUI || a.hasWorldDestination {
		t.Fatalf("panel press = owner %v destination %v", a.gestureOwner, a.hasWorldDestination)
	}
	if a.expedition.Workspace != ExpeditionWorkspaceStation || a.expedition.Phase != StationPhaseSell {
		t.Fatalf("panel press closed station = workspace %v phase %v", a.expedition.Workspace, a.expedition.Phase)
	}
}

func TestEscapePeelsOneStationLayerAtATime(t *testing.T) {
	a := New(1920, 1080, 0, 0)
	a.view = prototypeViewExpedition
	a.expedition = NewExpeditionState(ExpeditionDocked)
	a.openStationEvidence(StationPhaseSell)
	a.pressEscape()
	if a.expedition.Phase != StationPhaseHangar || a.expedition.Workspace != ExpeditionWorkspaceStation {
		t.Fatalf("esc on offer = phase %v workspace %v", a.expedition.Phase, a.expedition.Workspace)
	}
	a.pressEscape()
	if a.expedition.Workspace != ExpeditionWorkspaceNone {
		t.Fatalf("esc on home = workspace %v", a.expedition.Workspace)
	}
}

func (a *App) pressEscape() { a.escapeExpeditionSurface() }

func TestStationRouteArrivesAtTheDock(t *testing.T) {
	a := New(1920, 1080, 0, 0)
	a.view = prototypeViewExpedition
	a.expedition = NewExpeditionState(ExpeditionStationNearby)
	a.expedition.ActivateStationAction()
	for i := 0; i < returningArrivalFrames; i++ {
		a.updateExpeditionPresentation()
	}
	if !a.expedition.Docked || a.expedition.Returning {
		t.Fatalf("station route arrival = docked %v returning %v", a.expedition.Docked, a.expedition.Returning)
	}
	if len(a.expedition.CargoItems) == 0 {
		t.Fatal("arrival lost the returned haul")
	}
}

func TestDestinationRouteStaysUnderwayUntilInterrupted(t *testing.T) {
	a := New(1920, 1080, 0, 0)
	a.view = prototypeViewExpedition
	a.expedition = NewExpeditionState(ExpeditionNormal)
	a.expedition.Returning = true
	a.expedition.RouteLabel = "Ember Drift"
	for i := 0; i < returningArrivalFrames*2; i++ {
		a.updateExpeditionPresentation()
	}
	if !a.expedition.Returning || a.expedition.Docked {
		t.Fatalf("destination route arrival = returning %v docked %v", a.expedition.Returning, a.expedition.Docked)
	}
}

func TestPointerOwnerPriority(t *testing.T) {
	if got := pointerOwnerAt(true, true); got != pointerOwnerUI {
		t.Fatalf("UI and entity overlap owner = %v, want UI", got)
	}
	if got := pointerOwnerAt(false, true); got != pointerOwnerEntity {
		t.Fatalf("entity owner = %v, want entity", got)
	}
	if got := pointerOwnerAt(false, false); got != pointerOwnerWorld {
		t.Fatalf("empty owner = %v, want world", got)
	}
}

func TestExpeditionPresentationScalesClampToSupportedRange(t *testing.T) {
	a := New(1920, 1080, 0, 0)
	a.SetPresentationScales(.2, 4)
	if a.uiScale != .8 || a.textScale != 1.4 || a.expeditionUIScale() != 1.25 {
		t.Fatalf("lower/upper clamp = UI %.2f text %.2f expedition %.2f", a.uiScale, a.textScale, a.expeditionUIScale())
	}
	a.SetPresentationScales(2, .1)
	if a.uiScale != 1.25 || a.textScale != .8 || a.expeditionUIScale() != 1.25 {
		t.Fatalf("upper/lower clamp = UI %.2f text %.2f expedition %.2f", a.uiScale, a.textScale, a.expeditionUIScale())
	}
	a.SetPresentationScales(.8, .8)
	if a.expeditionUIScale() != .8 {
		t.Fatalf("minimum scales = %.2f, want .8", a.expeditionUIScale())
	}
}

func TestStepperPartsScaleWithExpeditionUI(t *testing.T) {
	a := New(1920, 1080, 0, 0)
	a.presentationScale = 1.25
	group, minus, value, plus := a.stepperControlParts(rect{100, 40, 500, 50})
	if group.w != 185 || minus.w != 45 || value.w != 95 || plus.w != 45 {
		t.Fatalf("scaled stepper geometry = group %+v minus %+v value %+v plus %+v", group, minus, value, plus)
	}
	if plus.x+plus.w != group.x+group.w {
		t.Fatalf("scaled stepper does not close its group: group %+v plus %+v", group, plus)
	}
}
