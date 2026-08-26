package ebitenapp

import "testing"

func TestDeathNoticeOpenHangarActionReturnsToHangar(t *testing.T) {
	g := &game{
		deathNoticeOpen:   true,
		returnSummaryOpen: true,
		profileOpen:       true,
		settings:          DefaultSettings(),
		width:             1920,
		height:            1080,
	}
	button := deathNoticeOpenHangarRect(g.connectedGalleryDeathPanel())
	if err := g.handleDeathNoticeClick(button.x+button.width/2, button.y+button.height/2, interfaceLayout{}); err != nil {
		t.Fatalf("handleDeathNoticeClick() error = %v", err)
	}
	if g.deathNoticeOpen {
		t.Fatal("death notice stayed open after pointer input")
	}
	if !g.stationOpen || g.stationTab != 0 {
		t.Fatalf("recovery workspace = open:%v tab:%d, want hangar tab", g.stationOpen, g.stationTab)
	}
	if g.returnSummaryOpen || g.profileOpen {
		t.Fatalf("recovery did not clear competing overlays: summary=%v profile=%v", g.returnSummaryOpen, g.profileOpen)
	}
}
