package ebitenapp

import "testing"

func TestDiagnosticsPanelLayoutStaysInsideViewport(t *testing.T) {
	for _, size := range [][2]int{{1920, 1080}, {1280, 720}, {640, 360}} {
		l := diagnosticsPanelLayout(size[0], size[1])
		if l.Panel.x < 0 || l.Panel.y < 0 || l.Panel.x+l.Panel.width > float32(size[0]) || l.Panel.y+l.Panel.height > float32(size[1]) {
			t.Fatalf("%dx%d panel = %+v; outside viewport", size[0], size[1], l.Panel)
		}
		for id, row := range l.Rows {
			if row.x < l.Switches.x || row.y < l.Switches.y || row.x+row.width > l.Switches.x+l.Switches.width || row.y+row.height > l.Switches.y+l.Switches.height {
				t.Fatalf("%dx%d row %q = %+v; outside switches %+v", size[0], size[1], id, row, l.Switches)
			}
		}
	}
}

func TestDiagnosticsPointerUsesGalleryControls(t *testing.T) {
	g := &game{width: 1920, height: 1080, settings: DefaultSettings(), cameraLookahead: .2}
	g.settings.Diagnostics = true
	l := diagnosticsPanelLayout(g.width, g.height)

	background := l.Rows["background"]
	if !g.handleDiagnosticsPointer(background.x+4, background.y+4, true, true) || g.settings.SpaceBackground {
		t.Fatal("background gallery switch did not consume the click and toggle")
	}

	if !g.handleDiagnosticsPointer(l.CameraTrack.x+l.CameraTrack.width, l.CameraTrack.y, true, true) || !g.diagnosticsSlider || g.cameraLookahead != .8 {
		t.Fatalf("camera slider start = active %t, value %.2f; want active 0.80", g.diagnosticsSlider, g.cameraLookahead)
	}
	if !g.handleDiagnosticsPointer(l.CameraTrack.x, l.CameraTrack.y, false, true) || g.cameraLookahead != 0 {
		t.Fatalf("camera slider drag = %.2f; want 0", g.cameraLookahead)
	}
	if !g.handleDiagnosticsPointer(l.CameraTrack.x, l.CameraTrack.y, false, false) || g.diagnosticsSlider {
		t.Fatal("camera slider release was not consumed or did not end drag")
	}

	if !g.handleDiagnosticsPointer(l.Close.x+2, l.Close.y+2, true, true) || g.settings.Diagnostics {
		t.Fatal("gallery close control did not close diagnostics")
	}
}
