package uiprototype

import (
	"bytes"
	"testing"
)

func TestQuietCockpitThemeHasDistinctSemanticRoles(t *testing.T) {
	theme := quietCockpitTheme()
	if theme.Canvas == theme.Surface || theme.Surface == theme.SurfaceRaised || theme.SurfaceRaised == theme.SurfaceInteractive {
		t.Fatal("surface depth roles must remain visually distinct")
	}
	if theme.Accent == theme.Warning || theme.Accent == theme.Danger || theme.Warning == theme.Danger {
		t.Fatal("status roles must remain visually distinct")
	}
	if theme.Text == theme.TextMuted || theme.TextMuted == theme.TextDisabled {
		t.Fatal("typography emphasis roles must remain distinct")
	}
}

func TestQuietCockpitThemeGeometryHierarchy(t *testing.T) {
	theme := quietCockpitTheme()
	if !(theme.RadiusSmall < theme.RadiusControl && theme.RadiusControl < theme.RadiusCard && theme.RadiusCard < theme.RadiusPanel) {
		t.Fatalf("radius hierarchy is not monotonic: %.1f %.1f %.1f %.1f", theme.RadiusSmall, theme.RadiusControl, theme.RadiusCard, theme.RadiusPanel)
	}
	if theme.BorderWidth <= 0 || theme.FocusWidth <= theme.BorderWidth || theme.IconStroke <= 0 {
		t.Fatalf("focus border %.1f must exceed quiet border %.1f", theme.FocusWidth, theme.BorderWidth)
	}
}

func TestQuietCockpitThemeExposesUsableSharedControlMetrics(t *testing.T) {
	theme := quietCockpitTheme()
	for name, value := range map[string]float32{
		"padding small": theme.PaddingSmall, "padding control": theme.PaddingControl,
		"padding panel": theme.PaddingPanel, "control height": theme.Components.ControlHeight,
		"field height": theme.Components.FieldHeight, "icon button size": theme.Components.IconButtonSize,
		"icon size": theme.Components.IconSize, "slider track": theme.Components.SliderTrackHeight,
		"meter track": theme.Components.MeterTrackHeight, "compact meter track": theme.Components.CompactMeterTrackHeight,
	} {
		if value <= 0 {
			t.Fatalf("%s must be positive, got %.1f", name, value)
		}
	}
	if !(theme.PaddingSmall < theme.PaddingControl && theme.PaddingControl < theme.PaddingPanel) {
		t.Fatalf("padding hierarchy is not monotonic: %.1f %.1f %.1f", theme.PaddingSmall, theme.PaddingControl, theme.PaddingPanel)
	}
	if theme.Components.IconSize >= theme.Components.IconButtonSize {
		t.Fatalf("icon %.1f does not fit button %.1f", theme.Components.IconSize, theme.Components.IconButtonSize)
	}
	if theme.Components.CompactMeterTrackHeight >= theme.Components.MeterTrackHeight {
		t.Fatalf("compact meter %.1f must be thinner than comfortable meter %.1f", theme.Components.CompactMeterTrackHeight, theme.Components.MeterTrackHeight)
	}
	if theme.Motion.Focus <= 0 {
		t.Fatal("focus animation duration must be positive")
	}
}

func TestSurfaceShaderReturnsPremultipliedAlpha(t *testing.T) {
	// Ebitengine consumes premultiplied shader output. Keep this explicit source
	// contract guarded even though pixel readback requires a running game loop.
	if !bytes.Contains(surfaceShaderSource, []byte("outAlpha := alpha*coverage")) ||
		!bytes.Contains(surfaceShaderSource, []byte("vec4(rgb*outAlpha, outAlpha)")) {
		t.Fatal("surface shader no longer premultiplies RGB by its covered output alpha")
	}
}

func TestSharedOverlayLayoutsRemainContainedAndOrdered(t *testing.T) {
	anchor := rect{x: 40, y: 20, w: 120, h: theme.Components.ControlHeight}
	popover, items := popoverLayout(anchor, 3)
	if len(items) != 3 || popover.x != anchor.x+anchor.w+theme.PaddingSmall {
		t.Fatalf("popover layout = %+v items=%d", popover, len(items))
	}
	for i, item := range items {
		if item.x != popover.x || item.w != popover.w || item.y != popover.y+float32(i)*item.h {
			t.Fatalf("popover item %d is not contiguous: %+v in %+v", i, item, popover)
		}
	}

	modal := confirmationLayout(rect{x: 10, y: 15, w: 420, h: 160})
	inside := func(child rect) bool {
		return child.x >= modal.Panel.x && child.y >= modal.Panel.y &&
			child.x+child.w <= modal.Panel.x+modal.Panel.w && child.y+child.h <= modal.Panel.y+modal.Panel.h
	}
	if !inside(modal.Cancel) || !inside(modal.Confirm) || !inside(modal.Close) {
		t.Fatalf("modal actions escape panel: %+v", modal)
	}
	if modal.Cancel.x+modal.Cancel.w > modal.Confirm.x {
		t.Fatalf("modal actions overlap: cancel=%+v confirm=%+v", modal.Cancel, modal.Confirm)
	}
}

func TestChoiceIndexNormalizationIsSafe(t *testing.T) {
	for _, test := range []struct {
		selected, count, want int
		valid                 bool
	}{{-4, 2, 0, true}, {1, 2, 1, true}, {8, 2, 1, true}, {0, 0, 0, false}} {
		got, valid := normalizedChoiceIndex(test.selected, test.count)
		if got != test.want || valid != test.valid {
			t.Fatalf("normalize(%d, %d) = %d,%v want %d,%v", test.selected, test.count, got, valid, test.want, test.valid)
		}
	}
}

func TestNavigationTrailGeometryCentersConnectorsInTheSharedRow(t *testing.T) {
	layout := navigationTrailGeometry(rect{x: 20, y: 30, w: 356, h: 40}, 3)
	if len(layout.Steps) != 3 || len(layout.Connectors) != 2 {
		t.Fatalf("navigation geometry counts = %d steps, %d connectors", len(layout.Steps), len(layout.Connectors))
	}
	for i, connector := range layout.Connectors {
		if connector.y != layout.Steps[i].y || connector.h != layout.Steps[i].h {
			t.Fatalf("connector %d is not centered in the shared row: %+v step=%+v", i, connector, layout.Steps[i])
		}
		if connector.x != layout.Steps[i].x+layout.Steps[i].w || layout.Steps[i+1].x != connector.x+connector.w {
			t.Fatalf("connector %d does not own the exact inter-step gap: %+v", i, connector)
		}
	}
}

func TestViewHeaderActionsStaySeparatedAndContained(t *testing.T) {
	layout := viewHeaderGeometry(rect{x: 12, y: 18, w: 420, h: 90})
	inside := func(child rect) bool {
		return child.x >= layout.Bar.x && child.y >= layout.Bar.y &&
			child.x+child.w <= layout.Bar.x+layout.Bar.w && child.y+child.h <= layout.Bar.y+layout.Bar.h
	}
	if !inside(layout.Back) || !inside(layout.Title) || !inside(layout.Close) {
		t.Fatalf("view-header actions escape their bar: %+v", layout)
	}
	if layout.Back.x+layout.Back.w > layout.Title.x || layout.Title.x+layout.Title.w > layout.Close.x {
		t.Fatalf("view-header regions overlap: %+v", layout)
	}
}
