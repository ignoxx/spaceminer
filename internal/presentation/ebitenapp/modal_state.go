package ebitenapp

// closeWorkspaceOverlays clears presentation-owned panels that would
// otherwise render underneath the next modal. Server-driven recovery/death
// state is intentionally left alone; it has its own higher-priority flow.
func (g *game) closeWorkspaceOverlays() {
	g.worldMapOpen = false
	g.settingsOpen = false
	g.settingsSlider = ""
	g.controlsOpen = false
	g.stationOpen = false
	g.returnSummaryOpen = false
	g.rebindingAction = ""
	g.mapMarkerTyping = false
	g.dismissProfile(profileDismissInput{modalTransition: true})
}

func (g *game) hasFocusedUI() bool {
	return g.worldMapOpen || g.settingsOpen || g.controlsOpen || g.stationOpen ||
		g.returnSummaryOpen || g.deathNoticeOpen || g.profileOpen
}

func (g *game) openSettingsModal() {
	g.closeWorkspaceOverlays()
	g.settingsOpen = true
}

func (g *game) openControlsModal() {
	g.closeWorkspaceOverlays()
	g.controlsOpen = true
}

func (g *game) openWorldMapModal() {
	g.closeWorkspaceOverlays()
	g.worldMapOpen = true
}

func (g *game) openStationWorkspace() {
	g.closeWorkspaceOverlays()
	g.stationHangarScrollReady = false
	g.stationHangarScrollDrag = false
	g.stationOpen = true
}

func (g *game) openReturnSummaryModal() {
	g.closeWorkspaceOverlays()
	g.returnSummaryOpen = true
}
