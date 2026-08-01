package ebitenapp

import "testing"

func TestUITextOriginCentersContentInComponentBounds(t *testing.T) {
	bounds := rectangle{x: 12, y: 18, width: 100, height: 36}
	x, y := uiTextOrigin(bounds, 40, 10, uiAlignCenter, uiAlignCenter)
	if x != 42 || y != 31 {
		t.Fatalf("centered origin = (%.1f, %.1f), want (42, 31)", x, y)
	}
}

func TestUITextOriginSupportsEdgeAlignment(t *testing.T) {
	bounds := rectangle{x: 12, y: 18, width: 100, height: 36}
	x, y := uiTextOrigin(bounds, 40, 10, uiAlignEnd, uiAlignEnd)
	if x != 72 || y != 44 {
		t.Fatalf("end origin = (%.1f, %.1f), want (72, 44)", x, y)
	}
}

func TestUITabRectsShareTheSameInteractiveGeometryAsTheirRenderer(t *testing.T) {
	tabs := uiTabs{Bounds: rectangle{x: 10, y: 20, width: 300, height: 36}, Labels: []string{"A", "B", "C"}}
	rects := tabs.Rects()
	if len(rects) != 3 {
		t.Fatalf("tab rect count = %d, want 3", len(rects))
	}
	if rects[0].x != 10 || rects[1].x != 110 || rects[2].x != 210 {
		t.Fatalf("unexpected tab x positions: %+v", rects)
	}
	if !rects[1].contains(150, 30) || rects[1].contains(105, 30) {
		t.Fatal("tab hit geometry does not match its bounds")
	}
}

func TestUIButtonStatesUseAStableSharedStyle(t *testing.T) {
	p := uiPalette{}
	active := newUIButton(rectangle{width: 100, height: 30}, "EQUIP", true, p, 1)
	disabled := newUIButton(rectangle{width: 100, height: 30}, "EQUIP", false, p, 1)
	selected := newUISelectedButton(rectangle{width: 100, height: 30}, "EQUIPPED", p, 1)
	if active.State != uiButtonEnabled || disabled.State != uiButtonDisabled || selected.State != uiButtonSelected {
		t.Fatalf("button states are not stable: active=%d disabled=%d selected=%d", active.State, disabled.State, selected.State)
	}
	if active.Style.Horizontal != uiAlignCenter || active.Style.Vertical != uiAlignCenter {
		t.Fatal("default button style is not centered")
	}
}

func TestUIRowStackKeepsDenseRowsInsideItsColumn(t *testing.T) {
	column := rectangle{x: 20, y: 30, width: 260, height: 411}
	rows := (uiRowStack{
		Bounds:    column,
		Count:     8,
		TopInset:  48,
		Gap:       12,
		MaxHeight: 36,
	}).Rects()
	if len(rows) != 8 {
		t.Fatalf("row count = %d, want 8", len(rows))
	}
	for i, row := range rows {
		if row.x < column.x || row.y < column.y || row.x+row.width > column.x+column.width || row.y+row.height > column.y+column.height {
			t.Fatalf("row %d escaped column: row=%+v column=%+v", i, row, column)
		}
	}
	if rows[len(rows)-1].height >= 36 {
		t.Fatal("dense stack did not reduce row height before overflowing")
	}
}

func TestUISettingRowSplitsLabelAndValueInsideBounds(t *testing.T) {
	row := newUISettingRow(rectangle{x: 10, y: 20, width: 210, height: 32}, "CONTROL REFERENCE", "PRESS KEY", uiPalette{}, 1)
	label, value := row.textBounds()
	if label.x < row.Bounds.x || value.x+value.width > row.Bounds.x+row.Bounds.width || label.y < row.Bounds.y || value.y+value.height > row.Bounds.y+row.Bounds.height {
		t.Fatalf("setting row text escaped row: label=%+v value=%+v row=%+v", label, value, row.Bounds)
	}
	if label.x+label.width > value.x {
		t.Fatalf("setting row text columns overlap: label=%+v value=%+v", label, value)
	}
}
