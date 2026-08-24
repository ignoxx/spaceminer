package ebitenapp

import (
	"fmt"
	"testing"

	"github.com/ignoxx/spaceminer/internal/session"
	spaceminerpb "github.com/ignoxx/spaceminer/proto/spaceminer/v1"
)

func TestStationHangarWindowKeepsEveryShipReachable(t *testing.T) {
	tests := []struct {
		selected int
		want     int
	}{{0, 0}, {4, 0}, {5, 1}, {9, 5}}
	for _, test := range tests {
		if got := stationHangarWindowStart(10, 5, test.selected); got != test.want {
			t.Fatalf("selected %d starts at %d, want %d", test.selected, got, test.want)
		}
	}
}

func TestStationHangarLayoutKeepsRowsInsideTheirColumn(t *testing.T) {
	area := rectangle{x: 20, y: 30, width: 800, height: 540}
	layout := stationHangarLayoutFor(area, 10, 1)
	if layout.Capacity != 5 {
		t.Fatalf("capacity = %d, want 5", layout.Capacity)
	}
	rows := stationHangarRows(layout.Rows, layout.Capacity, 1)
	preview, ok := stationHangarPreviewRect(layout, 1)
	if !ok || preview.y < rows[len(rows)-1].y+rows[len(rows)-1].height || preview.y+preview.height > layout.Rows.y+layout.Rows.height {
		t.Fatalf("continuation preview escaped the list: preview=%+v rows=%+v", preview, layout.Rows)
	}
	for i, row := range rows {
		if row.x < layout.Rows.x || row.y < layout.Rows.y || row.x+row.width > layout.Rows.x+layout.Rows.width || row.y+row.height > layout.Rows.y+layout.Rows.height {
			t.Fatalf("row %d escaped rows viewport: row=%+v viewport=%+v", i, row, layout.Rows)
		}
		if row.x+row.width >= layout.Detail.x {
			t.Fatalf("row %d overlaps detail panel: row=%+v detail=%+v", i, row, layout.Detail)
		}
	}
	primary, insurance := stationHangarActionRects(layout, 1)
	for name, action := range map[string]rectangle{"primary": primary, "insurance": insurance} {
		if action.x < layout.Detail.x || action.y < layout.Detail.y || action.x+action.width > layout.Detail.x+layout.Detail.width || action.y+action.height > layout.Detail.y+layout.Detail.height {
			t.Fatalf("%s action escaped detail: action=%+v detail=%+v", name, action, layout.Detail)
		}
	}
}

func TestStationHangarScrollbarCanBeDraggedToEveryViewport(t *testing.T) {
	g := &game{stationShipIndex: 0}
	layout := stationHangarLayoutFor(rectangle{x: 20, y: 30, width: 800, height: 540}, 10, 1)
	track, thumb, ok := stationHangarScrollBarGeometry(10, layout, 0)
	if !ok {
		t.Fatal("scrollbar geometry missing")
	}
	if !g.beginStationHangarScrollDrag(10, layout, thumb.x+thumb.width/2, thumb.y+thumb.height/2) {
		t.Fatal("thumb did not accept pointer drag")
	}
	g.updateStationHangarScrollDrag(10, layout, track.y+track.height)
	if g.stationHangarScrollStart != 5 {
		t.Fatalf("dragged viewport starts at %d, want 5", g.stationHangarScrollStart)
	}
	g.updateStationHangarScrollDrag(10, layout, track.y)
	if g.stationHangarScrollStart != 0 {
		t.Fatalf("dragged viewport returned to %d, want 0", g.stationHangarScrollStart)
	}
}

func TestStationHangarClickSelectsRowsFromVisibleWindow(t *testing.T) {
	ships := make([]session.ShipDefinition, 10)
	for i := range ships {
		ships[i] = session.ShipDefinition{ID: fmt.Sprintf("ship-%02d", i), Name: fmt.Sprintf("Ship %02d", i)}
	}
	g := &game{
		settings:         DefaultSettings(),
		width:            1920,
		height:           1080,
		stationOpen:      true,
		station:          &spaceminerpb.StationState{Docked: true},
		stationShipIndex: 7,
		content:          sessionContent{ships: ships},
	}
	layout := layoutFor(g.width, g.height, g.settings.UIScale)
	body := stationBodyRect(layout.Station)
	u := stationContentScale(body)
	hangar := stationHangarLayoutFor(body, len(ships), u)
	start := stationHangarWindowStart(len(ships), hangar.Capacity, g.stationShipIndex)
	row := stationHangarRows(hangar.Rows, hangar.Capacity, u)[0]
	if err := g.handleStationClick(row.x+row.width/2, row.y+row.height/2, layout); err != nil {
		t.Fatal(err)
	}
	if g.stationShipIndex != start || g.stationShipCursorID != ships[start].ID {
		t.Fatalf("clicked first visible row selected index=%d id=%q, want index=%d id=%q", g.stationShipIndex, g.stationShipCursorID, start, ships[start].ID)
	}
}

func TestMoveStationShipCursorClampsToAvailableShips(t *testing.T) {
	g := &game{content: sessionContent{ships: []session.ShipDefinition{{ID: "a", Name: "A"}, {ID: "b", Name: "B"}}}}
	if !g.moveStationShipCursor(99) || g.stationShipIndex != 1 || g.stationShipCursorID != "b" {
		t.Fatalf("forward clamp = index %d id %q", g.stationShipIndex, g.stationShipCursorID)
	}
	if !g.moveStationShipCursor(-99) || g.stationShipIndex != 0 || g.stationShipCursorID != "a" {
		t.Fatalf("backward clamp = index %d id %q", g.stationShipIndex, g.stationShipCursorID)
	}
}
