package uiprototype

import (
	"fmt"
	"image/color"

	"github.com/hajimehoshi/ebiten/v2"
)

type controlState struct {
	Hovered, Pressed, Focused, Selected, Disabled bool
}

type buttonVariant uint8

const (
	buttonSecondary buttonVariant = iota
	buttonPrimary
	buttonQuiet
	buttonDanger
)

type meterDensity uint8

const (
	meterComfortable meterDensity = iota
	meterCompact
)

type confirmationModalLayout struct {
	Panel, Cancel, Confirm, Close rect
}

type navigationTrailLayout struct {
	Steps, Connectors []rect
}

type viewHeaderLayout struct {
	Bar, Back, Title, Close rect
}

func (a *App) pointerState(bounds rect, selected, disabled bool) controlState {
	x, y := a.cursorPosition()
	worldDragCrossing := a.pointerDown && a.gestureOwner == pointerOwnerWorld
	hovered := !disabled && !worldDragCrossing && bounds.contains(x, y)
	return controlState{
		Hovered: hovered, Pressed: hovered && a.pointerDown,
		Selected: selected, Disabled: disabled,
	}
}

func (a *App) drawStyledButton(screen *ebiten.Image, bounds rect, label string, variant buttonVariant, state controlState) {
	fill, border, labelColor := theme.SurfaceInteractive, theme.BorderQuiet, theme.Text
	switch variant {
	case buttonPrimary:
		fill, border = theme.AccentSoft, theme.Accent
	case buttonQuiet:
		fill, border = theme.CanvasRaised, theme.BorderQuiet
	case buttonDanger:
		fill, border, labelColor = mixColor(theme.SurfaceInteractive, theme.Danger, .14), theme.Danger, theme.Text
	}
	if state.Selected && variant != buttonPrimary {
		fill, border = theme.AccentSoft, theme.Accent
	}
	if state.Disabled {
		fill, border, labelColor = theme.SurfaceDisabled, theme.BorderQuiet, theme.TextDisabled
	} else {
		hover := a.animate(motionKey("button-hover", bounds), choose(state.Hovered, float32(1), float32(0)), theme.Motion.Hover)
		press := a.animate(motionKey("button-press", bounds), choose(state.Pressed, float32(1), float32(0)), theme.Motion.Press)
		fill = mixColor(fill, theme.SurfaceHover, hover*.72)
		border = mixColor(border, theme.Border, hover)
		fill = mixColor(fill, theme.SurfacePressed, press)
		border = mixColor(border, theme.Accent, press)
	}
	a.drawSurface(screen, bounds, controlSurface(fill, border))
	a.labelRoleCentered(screen, label, bounds, typeLabel, labelColor)
}

func (a *App) drawIconButton(screen *ebiten.Image, bounds rect, kind iconKind, selected, disabled bool) {
	state := a.pointerState(bounds, selected, disabled)
	fill, border, iconColor := theme.SurfaceInteractive, theme.BorderQuiet, theme.Text
	if selected {
		fill, border, iconColor = theme.AccentSoft, theme.Accent, theme.Accent
	}
	if disabled {
		fill, border, iconColor = theme.SurfaceDisabled, theme.BorderQuiet, theme.TextDisabled
	} else {
		hover := a.animate(motionKey("icon-hover", bounds), choose(state.Hovered, float32(1), float32(0)), theme.Motion.Hover)
		press := a.animate(motionKey("icon-press", bounds), choose(state.Pressed, float32(1), float32(0)), theme.Motion.Press)
		fill = mixColor(fill, theme.SurfaceHover, hover)
		border = mixColor(border, theme.Border, hover)
		fill = mixColor(fill, theme.SurfacePressed, press)
		iconColor = mixColor(iconColor, theme.Accent, max(hover*.55, press))
	}
	a.drawSurface(screen, bounds, controlSurface(fill, border))
	a.drawIcon(screen, bounds, kind, iconColor)
}

func (a *App) drawRadioOption(screen *ebiten.Image, bounds rect, label string, selected bool) {
	state := a.pointerState(bounds, selected, false)
	centerX, centerY := bounds.x+12, bounds.y+bounds.h/2
	hover := a.animate(motionKey("radio-hover", bounds), choose(state.Hovered, float32(1), float32(0)), theme.Motion.Hover)
	a.fillCircle(screen, centerX, centerY, 11, mixColor(theme.CanvasRaised, theme.SurfaceHover, hover), true)
	a.strokeCircle(screen, centerX, centerY, 10.5, 1.5, choose(selected, theme.Accent, mixColor(theme.Border, theme.Highlight, hover*.45)), true)
	selectedAmount := a.animate(motionKey("radio-select", bounds), choose(selected, float32(1), float32(0)), theme.Motion.Toggle)
	if selectedAmount > .01 {
		a.fillCircle(screen, centerX, centerY, 5.5*selectedAmount, theme.Accent, true)
	}
	a.labelRoleVerticallyCentered(screen, label, rect{bounds.x + 31, bounds.y, bounds.w - 31, bounds.h}, typeLabel, choose(selected, theme.Text, theme.TextMuted))
}

func (a *App) drawSegmentedControl(screen *ebiten.Image, bounds rect, labels []string, selected int) {
	a.drawSurface(screen, bounds, controlSurface(theme.CanvasRaised, theme.BorderQuiet))
	segmentWidth := bounds.w / float32(len(labels))
	for i, label := range labels {
		segment := rect{bounds.x + float32(i)*segmentWidth, bounds.y, segmentWidth, bounds.h}
		if i == selected {
			selectedBounds := rect{segment.x + 3, segment.y + 3, segment.w - 6, segment.h - 6}
			a.drawSurface(screen, selectedBounds, surfaceStyle{Fill: theme.AccentSoft, Border: theme.Accent, Radius: max(2, theme.RadiusControl-3), BorderSize: theme.BorderWidth})
		}
		if i > 0 {
			a.strokeLine(screen, segment.x, bounds.y+8, segment.x, bounds.y+bounds.h-8, 1, theme.BorderQuiet, false)
		}
		a.labelRoleCentered(screen, label, segment, typeLabel, choose(i == selected, theme.Text, theme.TextMuted))
	}
}

func (a *App) drawSliderControl(screen *ebiten.Image, content, row rect, index int, label, readout string, amount float32) {
	a.labelRoleVerticallyCentered(screen, label, rect{row.x, row.y, 96, row.h}, typeLabel, theme.Text)
	readoutWidth, _ := a.labelRoleMeasure(readout, typeCaption)
	track, readoutBounds := sliderRowLayout(content, row, float32(readoutWidth))
	a.labelRoleVerticallyCentered(screen, readout, readoutBounds, typeCaption, theme.Accent)
	a.fillPill(screen, track, theme.CanvasRaised)
	a.fillPill(screen, rect{track.x, track.y, track.w * amount, track.h}, theme.Accent)
	knobX, knobY := track.x+track.w*amount, track.y+track.h/2
	a.fillCircle(screen, knobX, knobY, 8, theme.SurfaceRaised, true)
	a.strokeCircle(screen, knobX, knobY, 7.5, 1.5, theme.Accent, true)
	a.fillCircle(screen, knobX, knobY, 3, theme.Accent, true)
	a.sliders = append(a.sliders, sliderHit{bounds: rect{track.x, track.y - 10, track.w, 26}, index: index})
}

func (a *App) drawStepperControl(screen *ebiten.Image, bounds rect, label string, value int, suffix string, minimum, maximum int) {
	s := max(float32(.75), a.presentationScale)
	group, minus, valueBounds, plus := a.stepperControlParts(bounds)
	a.labelRoleVerticallyCentered(screen, label, rect{bounds.x, bounds.y, bounds.w - 158*s, bounds.h}, typeLabel, theme.Text)
	a.drawSurface(screen, group, controlSurface(theme.CanvasRaised, theme.BorderQuiet))
	for _, divider := range []float32{valueBounds.x, plus.x} {
		a.strokeLine(screen, divider, group.y+7*s, divider, group.y+group.h-7*s, 1, theme.BorderQuiet, false)
	}
	// A short pill is calmer and optically steadier than a font minus.
	a.fillPill(screen, rect{minus.x + 11*s, minus.y + minus.h/2 - s, 14 * s, 2 * s}, choose(value <= minimum, theme.TextDisabled, theme.Accent))
	a.drawIcon(screen, plus, iconAdd, choose(value >= maximum, theme.TextDisabled, theme.Accent))
	a.labelRoleCentered(screen, fmt.Sprintf("%d%s", value, suffix), valueBounds, typeCaption, theme.Text)
}

func (a *App) stepperControlParts(bounds rect) (group, minus, valueBounds, plus rect) {
	s := max(float32(.75), a.presentationScale)
	groupWidth := 148 * s
	minusWidth := 36 * s
	valueWidth := 76 * s
	group = rect{bounds.x + bounds.w - groupWidth, bounds.y, groupWidth, bounds.h}
	minus = rect{group.x, group.y, minusWidth, group.h}
	valueBounds = rect{group.x + minusWidth, group.y, valueWidth, group.h}
	plus = rect{valueBounds.x + valueBounds.w, group.y, minusWidth, group.h}
	return group, minus, valueBounds, plus
}

func (a *App) drawListRow(screen *ebiten.Image, bounds rect, label, value string, selected bool, marker color.RGBA) {
	fill := choose(selected, mixColor(theme.SurfaceInteractive, theme.AccentSoft, .48), theme.CanvasRaised)
	a.drawSurface(screen, bounds, surfaceStyle{Fill: fill, Border: choose(selected, theme.Border, theme.BorderQuiet), Radius: theme.RadiusSmall})
	if selected {
		a.fillPill(screen, rect{bounds.x + 5, bounds.y + 7, 3, bounds.h - 14}, marker)
	}
	a.labelRoleVerticallyCentered(screen, label, rect{bounds.x + 13, bounds.y, bounds.w - 100, bounds.h}, typeCaption, choose(selected, theme.Text, theme.TextMuted))
	valueWidth, _ := a.labelRoleMeasure(value, typeCaption)
	a.labelRoleVerticallyCentered(screen, value, rect{bounds.x + bounds.w - float32(valueWidth) - 12, bounds.y, float32(valueWidth), bounds.h}, typeCaption, theme.TextMuted)
}

func (a *App) drawMeterControl(screen *ebiten.Image, bounds rect, label, value string, amount float32, fill color.RGBA, density meterDensity) {
	amount = max(float32(0), min(float32(1), amount))
	a.labelRole(screen, label, bounds.x, bounds.y, typeLabel, theme.TextMuted)
	valueWidth, _ := a.labelRoleMeasure(value, typeLabel)
	a.labelRole(screen, value, bounds.x+bounds.w-float32(valueWidth), bounds.y, typeLabel, theme.Text)
	trackHeight := theme.Components.MeterTrackHeight
	trackY := bounds.y + 23
	if density == meterCompact {
		trackHeight = theme.Components.CompactMeterTrackHeight
		trackY = bounds.y + 18
	}
	track := rect{bounds.x, trackY, bounds.w, trackHeight}
	a.fillPill(screen, track, theme.CanvasRaised)
	a.fillPill(screen, rect{track.x, track.y, track.w * amount, track.h}, fill)
}

func (a *App) drawTabsControl(screen *ebiten.Image, bounds rect, labels []string, selected int, onSelect func(int)) {
	if len(labels) == 0 {
		return
	}
	tabWidth := bounds.w / float32(len(labels))
	for i, label := range labels {
		tab := rect{bounds.x + float32(i)*tabWidth, bounds.y, tabWidth, bounds.h}
		state := a.pointerState(tab, i == selected, false)
		if state.Selected {
			a.drawSurface(screen, rect{tab.x + 2, tab.y + 2, tab.w - 4, tab.h - 5}, surfaceStyle{Fill: mixColor(theme.SurfaceInteractive, theme.AccentSoft, .4), Border: theme.BorderQuiet, Radius: theme.RadiusSmall})
		} else if state.Hovered {
			a.drawSurface(screen, rect{tab.x + 2, tab.y + 2, tab.w - 4, tab.h - 5}, surfaceStyle{Fill: theme.SurfaceHover, Radius: theme.RadiusSmall})
		}
		a.labelRoleCentered(screen, label, tab, typeLabel, choose(state.Selected, theme.Text, theme.TextMuted))
		if state.Selected {
			a.fillPill(screen, rect{tab.x + theme.PaddingControl, tab.y + tab.h - 2, tab.w - 2*theme.PaddingControl, 2}, theme.Accent)
		}
		if onSelect != nil {
			index := i
			a.click(tab, func() { onSelect(index) })
		}
	}
}

func (a *App) drawNavigationStep(screen *ebiten.Image, bounds rect, label string, selected bool) {
	state := a.pointerState(bounds, selected, false)
	fill := choose(selected, theme.AccentSoft, theme.CanvasRaised)
	border := choose(selected, theme.Border, theme.BorderQuiet)
	if state.Hovered && !selected {
		fill = theme.SurfaceHover
		border = theme.Border
	}
	a.drawSurface(screen, bounds, controlSurface(fill, border))
	a.labelRoleCentered(screen, label, bounds, typeLabel, choose(selected, theme.Text, theme.TextMuted))
}

func navigationTrailGeometry(bounds rect, count int) navigationTrailLayout {
	if count <= 0 {
		return navigationTrailLayout{}
	}
	const connectorWidth = float32(28)
	available := bounds.w - connectorWidth*float32(max(0, count-1))
	stepWidth := min(float32(100), available/float32(count))
	height := min(bounds.h, theme.Components.ControlHeight)
	layout := navigationTrailLayout{
		Steps:      make([]rect, count),
		Connectors: make([]rect, max(0, count-1)),
	}
	x := bounds.x
	for i := range layout.Steps {
		layout.Steps[i] = rect{x, bounds.y, stepWidth, height}
		x += stepWidth
		if i < len(layout.Connectors) {
			layout.Connectors[i] = rect{x, bounds.y, connectorWidth, height}
			x += connectorWidth
		}
	}
	return layout
}

func (a *App) drawNavigationTrail(screen *ebiten.Image, bounds rect, labels []string, selected int, onSelect func(int)) {
	layout := navigationTrailGeometry(bounds, len(labels))
	for i, label := range labels {
		step := layout.Steps[i]
		a.drawNavigationStep(screen, step, label, i == selected)
		if onSelect != nil {
			index := i
			a.click(step, func() { onSelect(index) })
		}
		if i < len(layout.Connectors) {
			connector := layout.Connectors[i]
			// The connector owns the complete gap and shares the row's exact
			// vertical center, so its chevron cannot drift toward either step.
			a.drawIcon(screen, connector, iconChevronRight, mixColor(theme.Border, theme.TextMuted, .4))
		}
	}
}

func (a *App) breadcrumbGeometry(bounds rect, labels []string) navigationTrailLayout {
	const connectorWidth = float32(28)
	layout := navigationTrailLayout{
		Steps:      make([]rect, len(labels)),
		Connectors: make([]rect, max(0, len(labels)-1)),
	}
	x := bounds.x
	for i, label := range labels {
		width, _ := a.labelRoleMeasure(label, typeLabel)
		// A breadcrumb advances by the measured label width instead of a fixed
		// column. This keeps every separator visually equidistant from its two
		// neighbouring labels, regardless of word length.
		itemWidth := float32(width) + 12
		layout.Steps[i] = rect{x, bounds.y, itemWidth, bounds.h}
		x += itemWidth
		if i < len(layout.Connectors) {
			layout.Connectors[i] = rect{x, bounds.y, connectorWidth, bounds.h}
			x += connectorWidth
		}
	}
	return layout
}

func (a *App) drawBreadcrumbsControl(screen *ebiten.Image, bounds rect, labels []string, selected int, onSelect func(int)) {
	layout := a.breadcrumbGeometry(bounds, labels)
	for i, label := range labels {
		item := layout.Steps[i]
		state := a.pointerState(item, i == selected, false)
		if state.Hovered && !state.Selected {
			a.drawSurface(screen, rect{item.x, item.y + 4, item.w, item.h - 8}, surfaceStyle{Fill: theme.SurfaceHover, Radius: theme.RadiusSmall})
		}
		a.labelRoleCentered(screen, label, item, typeLabel, choose(i == selected, theme.Text, theme.TextMuted))
		if onSelect != nil {
			index := i
			a.click(item, func() { onSelect(index) })
		}
		if i < len(layout.Connectors) {
			a.drawIcon(screen, layout.Connectors[i], iconChevronRight, theme.Border)
		}
	}
}

func viewHeaderGeometry(bounds rect) viewHeaderLayout {
	bar := rect{bounds.x, bounds.y, min(bounds.w, 372), theme.Components.ControlHeight + 8}
	back := rect{bar.x + 4, bar.y + 4, 104, bar.h - 8}
	close := rect{bar.x + bar.w - 44, bar.y + 4, 40, bar.h - 8}
	title := rect{back.x + back.w + 8, bar.y, close.x - (back.x + back.w) - 16, bar.h}
	return viewHeaderLayout{Bar: bar, Back: back, Title: title, Close: close}
}

func (a *App) drawViewHeaderActions(screen *ebiten.Image, bounds rect, title string) viewHeaderLayout {
	layout := viewHeaderGeometry(bounds)
	a.drawSurface(screen, layout.Bar, surfaceStyle{Fill: theme.CanvasRaised, Border: theme.BorderQuiet, Radius: theme.RadiusControl})
	a.drawNavigationAction(screen, layout.Back, "Back", iconBack, buttonQuiet, false)
	a.labelRoleCentered(screen, title, layout.Title, typeLabel, theme.TextMuted)
	// Closing a view is neutral, not destructive. An icon-only trailing action
	// also mirrors where the control will live in real window title bars.
	a.drawIconButton(screen, layout.Close, iconClose, false, false)
	return layout
}

func (a *App) drawPaginationControl(screen *ebiten.Image, bounds rect, page, minimum, maximum int, onPage func(int)) {
	count := maximum - minimum + 1
	if count <= 0 {
		return
	}
	buttonSize := min(bounds.h, theme.Components.ControlHeight)
	gap := theme.PaddingSmall
	values := count + 2
	for i := 0; i < values; i++ {
		button := rect{bounds.x + float32(i)*(buttonSize+gap), bounds.y, buttonSize, buttonSize}
		isPrevious, isNext := i == 0, i == values-1
		value := minimum + i - 1
		selected := !isPrevious && !isNext && value == page
		disabled := (isPrevious && page <= minimum) || (isNext && page >= maximum)
		state := a.pointerState(button, selected, disabled)
		fill := choose(disabled, theme.SurfaceDisabled, choose(selected, theme.AccentSoft, theme.SurfaceInteractive))
		border := choose(selected, theme.Accent, theme.BorderQuiet)
		if state.Hovered && !selected {
			fill, border = theme.SurfaceHover, theme.Border
		}
		a.drawSurface(screen, button, controlSurface(fill, border))
		contentColor := choose(disabled, theme.TextDisabled, theme.Text)
		switch {
		case isPrevious:
			a.drawIcon(screen, button, iconChevronLeft, contentColor)
		case isNext:
			a.drawIcon(screen, button, iconChevronRight, contentColor)
		default:
			a.labelRoleCentered(screen, fmt.Sprintf("%d", value), button, typeLabel, contentColor)
		}
		if disabled || onPage == nil {
			continue
		}
		target := value
		if isPrevious {
			target = max(minimum, page-1)
		} else if isNext {
			target = min(maximum, page+1)
		}
		a.click(button, func() { onPage(target) })
	}
}

func (a *App) drawNavigationAction(screen *ebiten.Image, bounds rect, label string, icon iconKind, variant buttonVariant, disabled bool) {
	state := a.pointerState(bounds, false, disabled)
	fill, border, contentColor := theme.SurfaceInteractive, theme.BorderQuiet, theme.Text
	if variant == buttonQuiet {
		fill = theme.CanvasRaised
	} else if variant == buttonDanger {
		fill, border = mixColor(theme.SurfaceInteractive, theme.Danger, .14), theme.Danger
	}
	if disabled {
		fill, border, contentColor = theme.SurfaceDisabled, theme.BorderQuiet, theme.TextDisabled
	} else if state.Hovered {
		fill, border = theme.SurfaceHover, theme.Border
	}
	if state.Pressed {
		fill, border = theme.SurfacePressed, theme.Accent
	}
	a.drawSurface(screen, bounds, controlSurface(fill, border))
	a.drawIcon(screen, rect{bounds.x + theme.PaddingSmall, bounds.y, 30, bounds.h}, icon, contentColor)
	a.labelRoleVerticallyCentered(screen, label, rect{bounds.x + 39, bounds.y, bounds.w - 39 - theme.PaddingSmall, bounds.h}, typeLabel, contentColor)
}

func popoverLayout(anchor rect, choiceCount int) (rect, []rect) {
	choiceCount = max(0, choiceCount)
	itemHeight := theme.Components.ControlHeight - 6
	popover := rect{anchor.x + anchor.w + theme.PaddingSmall, anchor.y, 164, itemHeight * float32(choiceCount)}
	items := make([]rect, choiceCount)
	for i := range items {
		items[i] = rect{popover.x, popover.y + float32(i)*itemHeight, popover.w, itemHeight}
	}
	return popover, items
}

func (a *App) drawSelectPopover(screen *ebiten.Image, anchor rect, prefix string, choices []string, selected int, open bool) (rect, []rect) {
	selected, hasSelection := normalizedChoiceIndex(selected, len(choices))
	if !hasSelection {
		a.drawStyledButton(screen, anchor, prefix, buttonSecondary, a.pointerState(anchor, false, true))
		return rect{}, nil
	}
	a.drawStyledButton(screen, anchor, prefix+choices[selected], buttonSecondary, a.pointerState(anchor, false, false))
	if !open {
		return rect{}, nil
	}
	popover, items := popoverLayout(anchor, len(choices))
	a.drawSurface(screen, popover, surfaceStyle{Fill: theme.SurfaceRaised, Border: theme.Border, Radius: theme.RadiusControl, Shadow: true})
	for i, item := range items {
		if i == selected {
			a.drawSurface(screen, rect{item.x + 3, item.y + 3, item.w - 6, item.h - 6}, surfaceStyle{Fill: theme.SurfaceInteractive, Radius: theme.RadiusSmall})
		}
		a.labelRoleVerticallyCentered(screen, choices[i], rect{item.x + theme.PaddingControl, item.y, item.w - 2*theme.PaddingControl, item.h}, typeLabel, choose(i == selected, theme.Accent, theme.Text))
	}
	return popover, items
}

func normalizedChoiceIndex(selected, choiceCount int) (int, bool) {
	if choiceCount <= 0 {
		return 0, false
	}
	return max(0, min(choiceCount-1, selected)), true
}

func confirmationLayout(bounds rect) confirmationModalLayout {
	panel := rect{bounds.x, bounds.y, min(350, bounds.w), 96}
	return confirmationModalLayout{
		Panel:   panel,
		Cancel:  rect{panel.x + panel.w - 166, panel.y + 59, 72, 28},
		Confirm: rect{panel.x + panel.w - 88, panel.y + 59, 76, 28},
		Close:   rect{panel.x + panel.w - 34, panel.y + theme.PaddingSmall, 26, 26},
	}
}

func (a *App) drawConfirmationModal(screen *ebiten.Image, bounds rect, title, detail, confirmLabel string) confirmationModalLayout {
	layout := confirmationLayout(bounds)
	a.drawSurface(screen, layout.Panel, surfaceStyle{Fill: theme.SurfaceRaised, Border: theme.Border, Radius: theme.RadiusCard, Shadow: true, EdgeLight: true})
	a.labelRole(screen, title, layout.Panel.x+theme.PaddingControl, layout.Panel.y+theme.PaddingSmall, typeLabel, theme.Text)
	a.labelRole(screen, detail, layout.Panel.x+theme.PaddingControl, layout.Panel.y+30, typeCaption, theme.TextMuted)
	a.drawStyledButton(screen, layout.Cancel, "Cancel", buttonQuiet, a.pointerState(layout.Cancel, false, false))
	a.drawStyledButton(screen, layout.Confirm, confirmLabel, buttonPrimary, a.pointerState(layout.Confirm, false, false))
	a.drawIcon(screen, layout.Close, iconClose, theme.TextMuted)
	return layout
}

func (a *App) drawToast(screen *ebiten.Image, bounds rect, message string, tone color.RGBA) rect {
	a.drawSurface(screen, bounds, surfaceStyle{Fill: theme.SurfaceRaised, Border: theme.BorderQuiet, Radius: theme.RadiusSmall, Shadow: true})
	a.fillPill(screen, rect{bounds.x + 5, bounds.y + 5, 3, bounds.h - 10}, tone)
	close := rect{bounds.x + bounds.w - bounds.h, bounds.y, bounds.h, bounds.h}
	a.labelRoleVerticallyCentered(screen, message, rect{bounds.x + theme.PaddingControl, bounds.y, bounds.w - bounds.h - theme.PaddingPanel, bounds.h}, typeCaption, theme.Text)
	a.drawIcon(screen, close, iconClose, theme.TextMuted)
	a.strokeLine(screen, close.x, close.y+5, close.x, close.y+close.h-5, theme.BorderWidth, theme.Border, false)
	return close
}
