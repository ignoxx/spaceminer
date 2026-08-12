package uiprototype

import (
	"fmt"
	"image/color"
	"math"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/vector"
)

func (a *App) drawGallery(screen *ebiten.Image, area rect, scale float32) {
	pad := 24 * scale
	cardY := area.y + 24
	if a.category == 2 {
		a.labelRole(screen, "State preset", area.x+pad, area.y+18, typeLabel, theme.TextMuted)
		x := area.x + pad
		for i, p := range presets {
			r := rect{x, area.y + 46, 104 * scale, theme.Components.ControlHeight * scale}
			selected := i == a.preset
			a.drawButtonState(screen, r, p.name, selected, false)
			idx := i
			a.click(r, func() { a.preset = idx; a.feedback = presets[idx].name + " state applied" })
			x += r.w + 9
		}
		cardY = area.y + 116
	}
	available := area.w - 2*pad
	columnCount := 3
	cardHeight := 190 * scale
	rowStep := 210 * scale
	if scale < .7 {
		columnCount = 2
		cardHeight = 150
		rowStep = 160
	}
	if a.category == 5 {
		cardHeight = max(210, 210*scale)
		rowStep = max(230, 230*scale)
		if scale < .7 {
			cardHeight = 200
			rowStep = 210
		}
	}
	gap := 18 * scale
	column := (available - float32(columnCount-1)*gap) / float32(columnCount)
	for i, name := range categories[a.category].examples {
		row, col := i/columnCount, i%columnCount
		y, height := cardY+float32(row)*rowStep, cardHeight
		if a.category == 5 && scale < .7 {
			// The first row contains three full-height fields while the remaining
			// input specimens are intentionally lighter. Content-based row heights
			// keep all six visible at 1280×720 without shrinking the fields.
			rowHeights := [...]float32{204, 152, 152}
			y = cardY
			for previous := 0; previous < row; previous++ {
				y += rowHeights[previous] + 8
			}
			height = rowHeights[row]
		}
		r := rect{area.x + pad + float32(col)*(column+gap), y, column, height}
		a.componentCard(screen, r, name, i)
	}
}

func (a *App) componentCard(screen *ebiten.Image, r rect, name string, index int) {
	a.drawSurface(screen, r, cardSurface())
	pad := theme.PaddingPanel
	a.labelRole(screen, name, r.x+pad, r.y+13, typeHeading, theme.Text)
	a.drawSpecimen(screen, rect{r.x + pad, r.y + 44, r.w - 2*pad, r.h - 56}, name, index)
}

func (a *App) drawSpecimen(screen *ebiten.Image, r rect, name string, index int) {
	p := presets[a.preset]

	switch name {
	case "Typography":
		a.labelRole(screen, "Expedition ready", r.x, r.y, typeDisplay, theme.Text)
		a.labelRole(screen, "Crystal Reach · 12,480 GU", r.x, r.y+30, typeBody, theme.TextMuted)
		a.labelRole(screen, "New discovery: Asterite", r.x, r.y+56, typeLabel, theme.Accent)
	case "Theme tokens":
		colors := []color.RGBA{theme.CanvasRaised, theme.Surface, theme.SurfaceRaised, theme.Accent, theme.Text, theme.TextMuted, theme.Warning, theme.Danger}
		labels := []string{"Canvas", "Surface", "Raised", "Focus", "Text", "Muted", "Caution", "Danger"}
		step := min(float32(61), r.w/float32(len(colors)))
		for i, clr := range colors {
			token := rect{r.x + float32(i)*step, r.y, step - 12, 34}
			a.drawSurface(screen, token, surfaceStyle{Fill: clr, Border: theme.BorderQuiet, Radius: theme.RadiusSmall})
			a.labelRoleCentered(screen, labels[i], rect{token.x - 5, r.y + 39, token.w + 10, 22}, typeCaption, theme.TextMuted)
		}
	case "Spacing scale":
		for i, width := range []float32{8, 16, 24, 32, 48} {
			y := r.y + float32(i)*16
			a.fillOn(screen, rect{r.x, y, width * 3, 7}, theme.Accent)
			a.labelRole(screen, fmt.Sprintf("%d", int(width)), r.x+158, y-4, typeCaption, theme.TextMuted)
		}
		a.labelRole(screen, "Radii  4 · 7 · 9 · 12", r.x+220, r.y+58, typeCaption, theme.TextMuted)
	case "Icon placeholders":
		for i, kind := range foundationIconKinds {
			icon := rect{r.x + float32(i)*(theme.Components.IconButtonSize+10), r.y, theme.Components.IconButtonSize, theme.Components.IconButtonSize}
			a.drawSurface(screen, icon, controlSurface(theme.SurfaceInteractive, theme.BorderQuiet))
			a.drawIcon(screen, icon, kind, choose(i == 1, theme.Accent, theme.Text))
		}
		a.labelRole(screen, "Back · Add · Help · Close · Menu", r.x, r.y+54, typeCaption, theme.TextMuted)
	case "Dividers":
		a.labelRole(screen, "Section heading", r.x, r.y, typeBody, theme.Text)
		a.strokeLine(screen, r.x, r.y+27, r.x+r.w, r.y+27, 1, theme.Border, false)
		a.labelRole(screen, "Quiet content separation", r.x, r.y+39, typeCaption, theme.TextMuted)
		a.strokeLine(screen, r.x, r.y+65, r.x+r.w, r.y+65, 1, theme.AccentSoft, false)
	case "Interaction states":
		labels := []string{"Default", "Hover", "Pressed", "Disabled"}
		for i, label := range labels {
			button := rect{r.x + float32(i)*90, r.y, 80, 38}
			fills := []color.RGBA{theme.SurfaceInteractive, theme.SurfaceHover, theme.SurfacePressed, theme.SurfaceDisabled}
			fill := fills[i]
			mx, my := a.cursorPosition()
			if i < 3 && button.contains(mx, my) {
				fill = theme.SurfaceHover
			}
			if i < 3 && button.contains(mx, my) && a.pointerDown {
				fill = theme.SurfacePressed
			}
			a.drawSurface(screen, button, controlSurface(fill, choose(i == 2, theme.Accent, theme.BorderQuiet)))
			a.labelRoleCentered(screen, label, button, typeCaption, choose(i == 3, theme.TextDisabled, theme.Text))
			if i < 3 {
				value := label
				a.click(button, func() { a.feedback = value + " state pressed" })
			}
		}
	case "Buttons":
		for i, label := range []string{"Depart", "Compare", "Unavailable"} {
			button := rect{r.x + float32(i)*112, r.y, 100, theme.Components.ControlHeight}
			disabled := i == 2
			a.drawStyledButton(screen, button, label, choose(i == 0, buttonPrimary, buttonSecondary), a.pointerState(button, false, disabled))
			if !disabled {
				value := label
				a.click(button, func() { a.feedback = value + " pressed" })
			}
		}
	case "Icon buttons":
		for i, kind := range []iconKind{iconBack, iconAdd, iconClose, iconMenu} {
			button := rect{r.x + float32(i)*(theme.Components.IconButtonSize+14), r.y, theme.Components.IconButtonSize, theme.Components.IconButtonSize}
			a.drawIconButton(screen, button, kind, false, false)
			idx := i
			a.click(button, func() { a.feedback = fmt.Sprintf("Icon action %d pressed", idx+1) })
		}
	case "Toggle":
		for i, item := range []struct {
			label string
			on    bool
		}{{"Space background", true}, {"Reduced effects", false}} {
			y := r.y + float32(i)*32
			a.labelRoleVerticallyCentered(screen, item.label, rect{r.x, y, r.w - 70, 24}, typeLabel, theme.Text)
			track := rect{r.x + r.w - 48, y + 3, 46, 18}
			a.drawToggle(screen, track, a.toggles[i])
			idx := i
			a.click(rect{r.x, y, r.w, 26}, func() { a.toggles[idx] = !a.toggles[idx] })
		}
	case "Checkbox":
		for i, item := range []struct {
			label   string
			checked bool
		}{{"Show player labels", true}, {"Color-safe indicators", false}} {
			y := r.y + float32(i)*36
			info := ""
			if i == 0 {
				info = "Shows names above nearby ships."
			}
			row := rect{r.x, y, r.w, 24}
			a.drawCheckbox(screen, row, item.label, a.checks[i], info)
			idx := i
			labelWidth, _ := a.labelRoleMeasure(item.label, typeLabel)
			a.click(rect{row.x, row.y, min(row.w, 36+float32(labelWidth)), row.h}, func() { a.checks[idx] = !a.checks[idx] })
		}
	case "Radio group":
		for i, item := range []string{"Comfort", "Compact", "Minimal"} {
			x := r.x + float32(i)*112
			row := rect{x, r.y, 105, 30}
			a.drawRadioOption(screen, row, item, i == a.radio)
			idx := i
			a.click(row, func() { a.radio = idx })
		}
	case "Segmented control":
		labels := []string{"Overview", "Cargo", "Records"}
		segmentWidth := min(108, r.w/3)
		a.drawSegmentedControl(screen, rect{r.x, r.y, segmentWidth * 3, theme.Components.ControlHeight}, labels, a.segment)
		for i := range labels {
			segment := rect{r.x + float32(i)*segmentWidth, r.y, segmentWidth, theme.Components.ControlHeight}
			idx := i
			a.click(segment, func() { a.segment = idx })
		}
		a.labelRole(screen, "One choice from a compact set", r.x, r.y+55, typeCaption, theme.TextMuted)
	case "Progress bars":
		a.drawMeterControl(screen, rect{r.x, r.y, r.w, 40}, "EXPLORATION", "64%", .64, theme.Accent, meterComfortable)
		a.drawMeterControl(screen, rect{r.x, r.y + 47, r.w, 40}, "ACHIEVEMENT", "18 / 25", .72, theme.Text, meterComfortable)
	case "Status meters":
		a.drawMeterControl(screen, rect{r.x, r.y, r.w, 28}, "HULL", fmt.Sprintf("%d%%", int(p.hull*100)), float32(p.hull), choose(p.hull < .25, theme.Danger, theme.Accent), meterCompact)
		a.drawMeterControl(screen, rect{r.x, r.y + 34, r.w, 28}, "ENERGY", fmt.Sprintf("%d%%", int(p.energy*100)), float32(p.energy), choose(p.energy < .2, theme.Danger, theme.Accent), meterCompact)
		a.drawMeterControl(screen, rect{r.x, r.y + 68, r.w, 28}, "RADIATION", fmt.Sprintf("%d%%", int(p.radiation*100)), float32(p.radiation), choose(p.radiation > .75, theme.Danger, theme.Warning), meterCompact)
	case "Sliders":
		for i, item := range []struct {
			label, format string
		}{{"UI scale", "%d%%"}, {"Mining range", "%d GU"}} {
			y := r.y + float32(i)*44
			row := rect{r.x, y - 5, r.w, 30}
			amount := a.sliderValues[i]
			readout := fmt.Sprintf(item.format, choose(i == 0, int(amount*100), int(amount*800)))
			a.drawSliderControl(screen, r, row, i, item.label, readout, amount)
		}
	case "Steppers":
		for i, item := range []struct{ label, suffix string }{{"UI scale", "%"}, {"Text size", " px"}} {
			y := r.y + float32(i)*42
			minimum, maximum := choose(i == 0, 75, 12), choose(i == 0, 150, 24)
			row := rect{r.x, y, r.w, 32}
			a.drawStepperControl(screen, row, item.label, a.stepperValues[i], item.suffix, minimum, maximum)
			minus, plus := rect{row.x + row.w - 148, row.y, 36, row.h}, rect{row.x + row.w - 36, row.y, 36, row.h}
			idx := i
			if a.stepperValues[i] > minimum {
				a.click(minus, func() { a.stepperValues[idx] = boundedStepperValue(a.stepperValues[idx], -1, minimum, maximum) })
			}
			if a.stepperValues[i] < maximum {
				a.click(plus, func() { a.stepperValues[idx] = boundedStepperValue(a.stepperValues[idx], 1, minimum, maximum) })
			}
		}
	case "Capacity bar":
		amount := float64(p.cargo) / float64(p.cargoCapacity)
		a.drawMeterControl(screen, rect{r.x, r.y, r.w, 40}, "CARGO", fmt.Sprintf("%d / %d CU", p.cargo, p.cargoCapacity), float32(amount), choose(amount >= 1, theme.Warning, theme.Accent), meterComfortable)
		a.labelRole(screen, choose(amount >= 1, "Capacity reached", "Space available"), r.x, r.y+49, typeCaption, choose(amount >= 1, theme.Warning, theme.TextMuted))
	case "Loading indicator":
		a.labelRole(screen, "Entering the universe", r.x, r.y, typeBody, theme.Text)
		for i := 0; i < 5; i++ {
			wave := float32(.5 + .5*math.Sin(float64(a.loadingFrame)*.12-float64(i)*.9))
			strength := .12 + wave*.88
			a.fillCircle(screen, r.x+12+float32(i)*24, r.y+46, 4.5+wave*1.2, mixColor(theme.SurfaceInteractive, theme.Accent, strength), true)
		}
		a.labelRole(screen, "Synchronizing player state", r.x, r.y+63, typeCaption, theme.TextMuted)
	case "Tabs":
		labels := []string{"Overview", "Cargo", "Records"}
		a.drawTabsControl(screen, rect{r.x, r.y, min(r.w, 315), theme.Components.ControlHeight}, labels, a.tab, func(index int) { a.tab = index })
		a.labelRole(screen, "Active section · "+labels[a.tab], r.x, r.y+53, typeCaption, theme.TextMuted)
	case "Side navigation":
		steps := []string{"Station", "Hangar", "Depart"}
		for i, step := range steps {
			stepBounds := rect{r.x + float32(i)*112, r.y, 92, theme.Components.ControlHeight}
			a.drawNavigationStep(screen, stepBounds, step, i == a.navStep)
			idx := i
			a.click(stepBounds, func() { a.navStep = idx })
			if i < len(steps)-1 {
				a.drawIcon(screen, rect{stepBounds.x + 96, stepBounds.y + 7, 24, 24}, iconChevronRight, theme.TextMuted)
			}
		}
	case "Breadcrumbs":
		for i, step := range []string{"Station", "Hangar", "Wayfarer"} {
			x := r.x + float32(i)*112
			crumb := rect{x, r.y, 92, 32}
			a.labelRoleVerticallyCentered(screen, step, crumb, typeLabel, choose(i == a.navStep, theme.Text, theme.TextMuted))
			idx := i
			a.click(crumb, func() { a.navStep = idx; a.feedback = "Opened " + step })
			if i < 2 {
				a.drawIcon(screen, rect{x + 82, r.y + 4, 24, 24}, iconChevronRight, theme.Border)
			}
		}
	case "Pagination":
		a.drawPaginationControl(screen, rect{r.x, r.y, r.w, theme.Components.ControlHeight}, a.page, 1, 3, func(page int) { a.page = page })
	case "Back and close":
		for i, value := range []string{"Back", "Close"} {
			button := rect{r.x + float32(i)*124, r.y, 112, theme.Components.ControlHeight}
			a.drawNavigationAction(screen, button, value, choose(i == 0, iconBack, iconClose), choose(i == 0, buttonQuiet, buttonDanger), false)
			message := choose(i == 0, "Back: returned to previous view", "Close: dismissed current view")
			a.click(button, func() { a.navigationFeedback = message })
		}
		if a.navigationFeedback != "" {
			a.labelRole(screen, a.navigationFeedback, r.x, r.y+53, typeCaption, theme.Accent)
		}
	case "Shortcut hints":
		for i, item := range []struct{ key, label string }{{"M", "World map"}, {"Esc", "Close"}} {
			y := r.y + float32(i)*38
			key := rect{r.x, y, 48, 28}
			a.drawSurface(screen, key, controlSurface(theme.CanvasRaised, theme.BorderQuiet))
			a.labelRoleCentered(screen, item.key, key, typeCaption, theme.Accent)
			a.labelRoleVerticallyCentered(screen, item.label, rect{r.x + 62, y, 150, 28}, typeLabel, theme.Text)
			message := item.key + " · " + item.label + " shortcut pressed"
			a.click(rect{r.x, y, 180, 28}, func() { a.shortcutFeedback = message })
		}
		if a.shortcutFeedback != "" {
			a.labelRole(screen, a.shortcutFeedback, r.x, r.y+82, typeCaption, theme.Accent)
		}
	case "Panels":
		outer := rect{r.x, r.y, r.w, 76}
		a.drawSurface(screen, outer, surfaceStyle{Fill: theme.CanvasRaised, Border: theme.BorderQuiet, Radius: theme.RadiusControl})
		a.labelRole(screen, "Quiet surface", outer.x+theme.PaddingControl, outer.y+10, typeBody, theme.Text)
		a.labelRole(screen, "Groups related information without dominating.", outer.x+theme.PaddingControl, outer.y+38, typeCaption, theme.TextMuted)
	case "Cards":
		for i, item := range []string{"Wayfarer", "Asterite"} {
			card := rect{r.x + float32(i)*174, r.y, 160, 76}
			selected := i == a.selectedCard
			a.drawSurface(screen, card, controlSurface(choose(selected, mixColor(theme.SurfaceInteractive, theme.AccentSoft, .48), theme.SurfaceInteractive), choose(selected, theme.Border, theme.BorderQuiet)))
			if selected {
				a.fillPill(screen, rect{card.x + 7, card.y + 10, 3, card.h - 20}, theme.Accent)
			}
			a.labelRole(screen, item, card.x+theme.PaddingControl, card.y+10, typeBody, theme.Text)
			a.labelRole(screen, choose(i == 0, "Exploration ship", "New discovery"), card.x+theme.PaddingControl, card.y+39, typeCaption, theme.TextMuted)
			idx := i
			a.click(card, func() { a.selectedCard = idx })
		}
	case "List rows":
		for i, item := range []string{"Crystal Reach", "Ember Drift", "Quiet Expanse"} {
			row := rect{r.x, r.y + float32(i)*33, r.w, 29}
			a.drawListRow(screen, row, item, fmt.Sprintf("%d GU", (i+1)*4200), i == a.selectedRow, theme.Accent)
			idx := i
			a.click(row, func() { a.selectedRow = idx })
		}
	case "Tooltip":
		icon := rect{r.x + 8, r.y + 8, 22, 22}
		a.drawInfoButton(screen, icon, "Reduces hull loss in deep space.")
		a.labelRoleVerticallyCentered(screen, "Hover for radiation details · 200 ms delay", rect{r.x + 42, r.y, r.w - 42, 38}, typeCaption, theme.TextMuted)
	case "Scroll container":
		values := []string{"Asterite", "Vesper glass", "Emberstone", "Quiet crystal", "Solar iron"}
		for i := 0; i < 3; i++ {
			value := values[i+a.scrollOffset]
			row := rect{r.x, r.y + float32(i)*27, r.w - 16, 23}
			a.drawListRow(screen, row, value, "", i == 1, theme.Accent)
		}
		a.scrollTrack = rect{r.x + r.w - 20, r.y, 20, 77}
		visualTrack := rect{a.scrollTrack.x + 6, a.scrollTrack.y, 8, a.scrollTrack.h}
		a.fillPill(screen, visualTrack, theme.SurfaceInteractive)
		thumb := a.scrollThumb()
		a.fillPill(screen, rect{thumb.x + 6, thumb.y, 8, thumb.h}, theme.Accent)
		a.scrollBounds = rect{r.x, r.y, r.w, 81}
	case "Collapsible section":
		header := rect{r.x, r.y, r.w, 34}
		a.drawSurface(screen, header, controlSurface(theme.SurfaceInteractive, theme.BorderQuiet))
		a.drawIcon(screen, rect{header.x + 5, header.y + 5, 24, 24}, choose(a.collapsed, iconChevronRight, iconChevronDown), theme.Accent)
		a.labelRoleVerticallyCentered(screen, "Advanced statistics", rect{header.x + 34, header.y, 170, header.h}, typeLabel, theme.Text)
		a.labelRoleCentered(screen, choose(a.collapsed, "COLLAPSED", "EXPANDED"), rect{header.x + header.w - 88, header.y, 78, header.h}, typeCaption, theme.TextMuted)
		a.click(header, func() { a.collapsed = !a.collapsed })
		if !a.collapsed {
			a.labelRole(screen, "Mining range", r.x+14, r.y+47, typeCaption, theme.TextMuted)
			a.labelRole(screen, "420 GU", r.x+r.w-64, r.y+47, typeCaption, theme.Text)
		}
	case "Comparison rows":
		a.labelRole(screen, "STAT", r.x, r.y, typeCaption, theme.TextMuted)
		a.labelRole(screen, "CURRENT", r.x+r.w-152, r.y, typeCaption, theme.TextMuted)
		a.labelRole(screen, "OTHER", r.x+r.w-70, r.y, typeCaption, theme.TextMuted)
		for i, item := range []struct{ label, current, other string }{{"Cargo", "24", "40"}, {"Speed", "82", "64"}} {
			y := r.y + 24 + float32(i)*29
			a.labelRole(screen, item.label, r.x, y, typeCaption, theme.Text)
			a.labelRole(screen, item.current, r.x+r.w-135, y, typeCaption, theme.Accent)
			a.labelRole(screen, item.other, r.x+r.w-57, y, typeCaption, theme.Text)
		}
	case "Text field":
		fieldHeight := theme.Components.FieldHeight
		a.drawEditableTextField(screen, rect{r.x, r.y, r.w, fieldHeight}, fieldWaypoint, "Waypoint", "Name this waypoint…")
		a.drawEditableTextField(screen, rect{r.x, r.y + fieldHeight + 10, r.w, fieldHeight}, fieldName, "Name", "Name this waypoint…")
		a.drawEditableTextField(screen, rect{r.x, r.y + (fieldHeight+10)*2, r.w, fieldHeight}, fieldUnlabelled, "", "Unlabelled waypoint…")
	case "Chat input":
		field := rect{r.x, r.y, r.w - 88, theme.Components.FieldHeight}
		a.drawEditableTextField(screen, field, fieldChat, "Chat", "Share a discovery…")
		send := rect{field.x + field.w + 8, field.y, 80, field.h}
		a.drawButton(screen, send, "Send", true)
		a.click(send, func() {
			if a.chatValue != "" {
				a.feedback = "Sent: " + a.chatValue
				a.chatValue = ""
			}
			a.focusedField = -1
		})
	case "Popover":
		choices := []string{"Distance", "Value"}
		anchor := rect{r.x, r.y, 132, theme.Components.ControlHeight}
		popover, items := a.drawSelectPopover(screen, anchor, "Sort: ", choices, a.popoverChoice, a.popoverOpen)
		a.click(anchor, func() { a.popoverOpen = !a.popoverOpen })
		if a.popoverOpen {
			a.popoverBounds = rect{anchor.x, anchor.y, popover.x + popover.w - anchor.x, max(anchor.h, popover.h)}
			for i, item := range items {
				value := choices[i]
				choice, choiceIndex := value, i
				a.click(item, func() { a.popoverChoice = choiceIndex; a.feedback = "Sorted by " + choice; a.popoverOpen = false })
			}
		}
	case "Modal":
		if !a.modalOpen {
			trigger := rect{r.x, r.y, 152, theme.Components.ControlHeight}
			a.drawStyledButton(screen, trigger, "Return to station", buttonSecondary, a.pointerState(trigger, false, false))
			a.click(trigger, func() { a.modalOpen = true; a.popoverOpen = false; a.focusedField = -1 })
		} else {
			layout := a.drawConfirmationModal(screen, r, "Return to station?", "Current autopilot will be cancelled.", "Return")
			a.clickModal(layout.Cancel, func() { a.modalOpen = false })
			a.clickModal(layout.Confirm, func() { a.modalOpen = false; a.feedback = "Return confirmed" })
			a.clickModal(layout.Close, func() { a.modalOpen = false })
		}
	case "Notifications":
		a.labelRole(screen, "Top-right overlay · newest first", r.x, r.y, typeCaption, theme.TextMuted)
		visible := 0
		for i, notice := range []struct {
			text string
			clr  color.RGBA
		}{{"NEW DISCOVERY · Asterite", theme.Accent}, {"CARGO FULL · Return to station", theme.Warning}} {
			if !a.notices[i] {
				continue
			}
			toast := rect{r.x + r.w - 306, r.y + 24 + float32(visible)*39, 306, 34}
			close := a.drawToast(screen, toast, notice.text, notice.clr)
			idx := i
			a.click(close, func() { a.notices[idx] = false })
			visible++
		}
		if visible == 0 {
			restore := rect{r.x, r.y + 24, 122, 32}
			a.drawButton(screen, restore, "Restore notices", false)
			a.click(restore, func() { a.notices = [2]bool{true, true} })
		}
	default:
		a.labelRole(screen, fmt.Sprintf("Missing specimen: %s (%d)", name, index), r.x, r.y, typeBody, theme.Danger)
	}
}

func boundedStepperValue(value, delta, minimum, maximum int) int {
	return max(minimum, min(maximum, value+delta))
}

func sliderRowLayout(content, row rect, measuredReadoutWidth float32) (rect, rect) {
	const knobRadius = float32(9)
	readoutWidth := max(52, measuredReadoutWidth)
	readout := rect{content.x + content.w - readoutWidth, row.y, readoutWidth, row.h}
	trackX := content.x + 104
	// The clear gap includes the knob radius, so even a 100% value can never
	// obscure the readout at compact responsive widths.
	trackRight := readout.x - knobRadius - 12
	trackHeight := theme.Components.SliderTrackHeight
	return rect{trackX, row.y + (row.h-trackHeight)/2, max(24, trackRight-trackX), trackHeight}, readout
}

func (a *App) fillPill(screen *ebiten.Image, bounds rect, clr color.RGBA) {
	if bounds.w >= bounds.h {
		radius := bounds.h / 2
		a.fillOn(screen, rect{bounds.x + radius, bounds.y, bounds.w - 2*radius, bounds.h}, clr)
		a.fillCircle(screen, bounds.x+radius, bounds.y+radius, radius, clr, true)
		a.fillCircle(screen, bounds.x+bounds.w-radius, bounds.y+radius, radius, clr, true)
		return
	}
	radius := bounds.w / 2
	a.fillOn(screen, rect{bounds.x, bounds.y + radius, bounds.w, bounds.h - 2*radius}, clr)
	a.fillCircle(screen, bounds.x+radius, bounds.y+radius, radius, clr, true)
	a.fillCircle(screen, bounds.x+radius, bounds.y+bounds.h-radius, radius, clr, true)
}

type iconKind uint8

const (
	iconBack iconKind = iota
	iconAdd
	iconHelp
	iconClose
	iconMenu
	iconInfo
	iconCheck
	iconChevronLeft
	iconChevronRight
	iconChevronDown
)

var foundationIconKinds = [...]iconKind{iconBack, iconAdd, iconHelp, iconClose, iconMenu}

func (a *App) drawIcon(screen *ebiten.Image, bounds rect, kind iconKind, clr color.RGBA) {
	size := min(theme.Components.IconSize, min(bounds.w, bounds.h)-4)
	left, top := bounds.x+(bounds.w-size)/2, bounds.y+(bounds.h-size)/2
	point := func(x, y float32) (float32, float32) { return left + x*size/24, top + y*size/24 }
	var path vector.Path
	move := func(x, y float32) {
		px, py := point(x, y)
		path.MoveTo(px*float32(a.renderScale), py*float32(a.renderScale))
	}
	line := func(x, y float32) {
		px, py := point(x, y)
		path.LineTo(px*float32(a.renderScale), py*float32(a.renderScale))
	}
	quad := func(cx, cy, x, y float32) {
		pcx, pcy := point(cx, cy)
		px, py := point(x, y)
		path.QuadTo(pcx*float32(a.renderScale), pcy*float32(a.renderScale), px*float32(a.renderScale), py*float32(a.renderScale))
	}
	switch kind {
	case iconBack:
		move(20, 12)
		line(4, 12)
		move(10, 6)
		line(4, 12)
		line(10, 18)
	case iconAdd:
		move(12, 4)
		line(12, 20)
		move(4, 12)
		line(20, 12)
	case iconHelp:
		move(9.4, 9)
		quad(10, 6.5, 12.4, 6.5)
		quad(15.4, 6.5, 15.4, 9)
		quad(15.4, 10.8, 12.2, 12.4)
		line(12.2, 14)
		a.strokeCircle(screen, bounds.x+bounds.w/2, bounds.y+bounds.h/2, size/2-1, theme.IconStroke, clr, true)
		a.fillCircle(screen, bounds.x+bounds.w/2, top+size*19/24, 1, clr, true)
	case iconClose:
		move(5, 5)
		line(19, 19)
		move(19, 5)
		line(5, 19)
	case iconMenu:
		move(4, 6)
		line(20, 6)
		move(4, 12)
		line(20, 12)
		move(4, 18)
		line(20, 18)
	case iconInfo:
		move(12, 10.5)
		line(12, 17)
		a.fillCircle(screen, bounds.x+bounds.w/2, top+size*6.5/24, 1, clr, true)
		a.strokeCircle(screen, bounds.x+bounds.w/2, bounds.y+bounds.h/2, size/2-1, theme.IconStroke, clr, true)
	case iconCheck:
		move(4, 12.5)
		line(9.5, 18)
		line(20, 6)
	case iconChevronLeft:
		move(15, 5)
		line(8, 12)
		line(15, 19)
	case iconChevronRight:
		move(9, 5)
		line(16, 12)
		line(9, 19)
	case iconChevronDown:
		move(5, 9)
		line(12, 16)
		line(19, 9)
	}
	op := &vector.DrawPathOptions{AntiAlias: true}
	op.ColorScale.ScaleWithColor(clr)
	vector.StrokePath(screen, &path, &vector.StrokeOptions{Width: theme.IconStroke * float32(a.renderScale), LineCap: vector.LineCapRound, LineJoin: vector.LineJoinRound}, op)
}
