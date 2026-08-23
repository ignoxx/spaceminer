package ebitenapp

import "testing"

func TestDeathNoticeClickReturnsToHangarFromAnyPointerTarget(t *testing.T) {
	g := &game{
		deathNoticeOpen:   true,
		returnSummaryOpen: true,
		profileOpen:       true,
	}
	if err := g.handleDeathNoticeClick(-100, -100, interfaceLayout{}); err != nil {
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
