package ebitenapp

import "testing"

func TestWorkspaceModalsAreMutuallyExclusive(t *testing.T) {
	g := &game{
		worldMapOpen:      true,
		settingsOpen:      true,
		controlsOpen:      true,
		stationOpen:       true,
		returnSummaryOpen: true,
		profileOpen:       true,
		profileAccountID:  "pilot",
		rebindingAction:   "controls",
		mapMarkerTyping:   true,
	}

	for _, test := range []struct {
		name string
		open func()
		want func(*game) bool
	}{
		{name: "settings", open: g.openSettingsModal, want: func(g *game) bool { return g.settingsOpen }},
		{name: "controls", open: g.openControlsModal, want: func(g *game) bool { return g.controlsOpen }},
		{name: "map", open: g.openWorldMapModal, want: func(g *game) bool { return g.worldMapOpen }},
		{name: "station", open: g.openStationWorkspace, want: func(g *game) bool { return g.stationOpen }},
		{name: "summary", open: g.openReturnSummaryModal, want: func(g *game) bool { return g.returnSummaryOpen }},
	} {
		t.Run(test.name, func(t *testing.T) {
			g.closeWorkspaceOverlays()
			test.open()
			if !test.want(g) {
				t.Fatalf("%s did not open: %+v", test.name, g)
			}
			if g.rebindingAction != "" || g.mapMarkerTyping {
				t.Fatalf("%s left hidden input capture active: rebinding=%q markerTyping=%t", test.name, g.rebindingAction, g.mapMarkerTyping)
			}
			if (g.worldMapOpen && test.name != "map") ||
				(g.settingsOpen && test.name != "settings") ||
				(g.controlsOpen && test.name != "controls") ||
				(g.stationOpen && test.name != "station") ||
				(g.returnSummaryOpen && test.name != "summary") ||
				g.profileOpen {
				t.Fatalf("%s left an overlapping modal open: map=%t settings=%t controls=%t station=%t summary=%t profile=%t", test.name, g.worldMapOpen, g.settingsOpen, g.controlsOpen, g.stationOpen, g.returnSummaryOpen, g.profileOpen)
			}
		})
	}
}
