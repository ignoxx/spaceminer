package uiprototype

import (
	"fmt"
	"image/color"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/vector"
)

func (a *App) drawGallery(screen *ebiten.Image, area rect, scale float32) {
	pad := 24 * scale
	cardY := area.y + 24
	if a.category == 2 {
		a.label(screen, "State preset", area.x+pad, area.y+18, .9, muted)
		x := area.x + pad
		for i, p := range presets {
			r := rect{x, area.y + 46, 104 * scale, 40 * scale}
			selected := i == a.preset
			a.fillOn(screen, r, choose(selected, accent, panelAlt))
			a.labelCentered(screen, p.name, r, .82, choose(selected, background, primary))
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
		r := rect{area.x + pad + float32(col)*(column+gap), cardY + float32(row)*rowStep, column, cardHeight}
		a.componentCard(screen, r, name, i)
	}
}

func (a *App) componentCard(screen *ebiten.Image, r rect, name string, index int) {
	a.fillOn(screen, r, panel)
	vector.StrokeRect(screen, r.x, r.y, r.w, r.h, 1, line, false)
	a.label(screen, name, r.x+16, r.y+13, 1.02, primary)
	a.drawSpecimen(screen, rect{r.x + 16, r.y + 44, r.w - 32, r.h - 56}, name, index)
}

func (a *App) drawSpecimen(screen *ebiten.Image, r rect, name string, index int) {
	p := presets[a.preset]
	bar := func(label, value string, amount float64, clr color.RGBA, y float32) {
		a.label(screen, label, r.x, y, .78, muted)
		a.label(screen, value, r.x+r.w-98, y, .78, primary)
		track := rect{r.x, y + 23, r.w, 10}
		a.fillOn(screen, track, panelAlt)
		a.fillOn(screen, rect{track.x, track.y, track.w * float32(amount), track.h}, clr)
	}

	switch name {
	case "Typography":
		a.label(screen, "Expedition ready", r.x, r.y, 1.32, primary)
		a.label(screen, "Crystal Reach · 12,480 GU", r.x, r.y+30, .88, muted)
		a.label(screen, "New discovery: Asterite", r.x, r.y+56, .8, accent)
	case "Colour tokens":
		colors := []color.RGBA{accent, primary, muted, warning, danger}
		for i, clr := range colors {
			a.fillOn(screen, rect{r.x + float32(i)*48, r.y, 36, 36}, clr)
		}
		a.label(screen, "Info · Text · Muted · Caution · Danger", r.x, r.y+50, .72, muted)
	case "Spacing scale":
		for i, width := range []float32{8, 16, 24, 32, 48} {
			y := r.y + float32(i)*16
			a.fillOn(screen, rect{r.x, y, width * 3, 7}, accent)
			a.label(screen, fmt.Sprintf("%d", int(width)), r.x+158, y-4, .68, muted)
		}
	case "Icon placeholders":
		for i, kind := range foundationIconKinds {
			icon := rect{r.x + float32(i)*52, r.y, 40, 40}
			a.fillOn(screen, icon, panelAlt)
			a.drawIcon(screen, icon, kind, choose(i == 1, accent, primary))
		}
		a.label(screen, "Back · Add · Help · Close · Menu", r.x, r.y+54, .7, muted)
	case "Dividers":
		a.label(screen, "Section heading", r.x, r.y, .82, primary)
		vector.StrokeLine(screen, r.x, r.y+27, r.x+r.w, r.y+27, 1, line, false)
		a.label(screen, "Quiet content separation", r.x, r.y+39, .74, muted)
		vector.StrokeLine(screen, r.x, r.y+65, r.x+r.w, r.y+65, 2, accent, false)
	case "Interaction states":
		labels := []string{"Default", "Hover", "Pressed", "Disabled"}
		for i, label := range labels {
			button := rect{r.x + float32(i)*90, r.y, 80, 38}
			fills := []color.RGBA{panelAlt, color.RGBA{R: 34, G: 57, B: 70, A: 255}, accent, color.RGBA{R: 23, G: 31, B: 40, A: 255}}
			fill := fills[i]
			mx, my := ebiten.CursorPosition()
			if i < 3 && button.contains(mx, my) {
				fill = color.RGBA{R: 34, G: 57, B: 70, A: 255}
			}
			if i < 3 && button.contains(mx, my) && ebiten.IsMouseButtonPressed(ebiten.MouseButtonLeft) {
				fill = accent
			}
			a.fillOn(screen, button, fill)
			a.labelCentered(screen, label, button, .68, choose(i == 3, muted, choose(i == 2, background, primary)))
			if i < 3 {
				value := label
				a.click(button, func() { a.feedback = value + " state pressed" })
			}
		}
	case "Buttons":
		for i, label := range []string{"Depart", "Compare", "Unavailable"} {
			button := rect{r.x + float32(i)*112, r.y, 100, 38}
			disabled := i == 2
			a.drawButtonState(screen, button, label, false, disabled)
			if !disabled {
				value := label
				a.click(button, func() { a.feedback = value + " pressed" })
			}
		}
	case "Icon buttons":
		for i, kind := range []iconKind{iconBack, iconAdd, iconClose, iconMenu} {
			button := rect{r.x + float32(i)*56, r.y, 42, 42}
			mx, my := ebiten.CursorPosition()
			pressed := button.contains(mx, my) && ebiten.IsMouseButtonPressed(ebiten.MouseButtonLeft)
			a.fillOn(screen, button, choose(pressed, accent, panelAlt))
			a.drawIcon(screen, button, kind, choose(pressed, background, primary))
			idx := i
			a.click(button, func() { a.feedback = fmt.Sprintf("Icon action %d pressed", idx+1) })
		}
	case "Toggle":
		for i, item := range []struct {
			label string
			on    bool
		}{{"Space background", true}, {"Reduced effects", false}} {
			y := r.y + float32(i)*32
			a.labelVerticallyCentered(screen, item.label, rect{r.x, y, r.w - 70, 24}, .78, primary)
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
			labelWidth, _ := a.labelMeasure(item.label, .78)
			a.click(rect{row.x, row.y, min(row.w, 36+float32(labelWidth)), row.h}, func() { a.checks[idx] = !a.checks[idx] })
		}
	case "Radio group":
		for i, item := range []string{"Comfort", "Compact", "Minimal"} {
			x := r.x + float32(i)*112
			row := rect{x, r.y, 105, 30}
			centerY := row.y + row.h/2
			vector.FillCircle(screen, x+12, centerY, 11, color.RGBA{R: 13, G: 21, B: 30, A: 255}, true)
			vector.StrokeCircle(screen, x+12, centerY, 10.5, 1.5, choose(i == a.radio, accent, line), true)
			if i == 0 {
				vector.FillCircle(screen, x+12, centerY, 5.5, choose(a.radio == i, accent, panelAlt), true)
			}
			if i != 0 && a.radio == i {
				vector.FillCircle(screen, x+12, centerY, 5.5, accent, true)
			}
			a.labelVerticallyCentered(screen, item, rect{x + 31, row.y, row.w - 31, row.h}, .74, choose(i == a.radio, primary, muted))
			idx := i
			a.click(row, func() { a.radio = idx })
		}
	case "Segmented control":
		segmentWidth := min(108, r.w/3)
		for i, item := range []string{"Overview", "Cargo", "Records"} {
			segment := rect{r.x + float32(i)*segmentWidth, r.y, segmentWidth, 40}
			a.fillOn(screen, segment, choose(i == a.segment, accent, panelAlt))
			a.labelCentered(screen, item, segment, .74, choose(i == a.segment, background, muted))
			idx := i
			a.click(segment, func() { a.segment = idx })
		}
		a.label(screen, "One choice from a compact set", r.x, r.y+55, .72, muted)
	case "Progress bars":
		bar("EXPLORATION", "64%", .64, accent, r.y)
		bar("ACHIEVEMENT", "18 / 25", .72, primary, r.y+47)
	case "Status meters":
		meter := func(label string, amount float64, clr color.RGBA, y float32) {
			a.label(screen, label, r.x, y, .7, muted)
			a.label(screen, fmt.Sprintf("%d%%", int(amount*100)), r.x+r.w-60, y, .7, primary)
			track := rect{r.x, y + 18, r.w, 7}
			a.fillOn(screen, track, panelAlt)
			a.fillOn(screen, rect{track.x, track.y, track.w * float32(amount), track.h}, clr)
		}
		meter("HULL", p.hull, choose(p.hull < .25, danger, accent), r.y)
		meter("ENERGY", p.energy, choose(p.energy < .2, danger, accent), r.y+34)
		meter("RADIATION", p.radiation, choose(p.radiation > .75, danger, warning), r.y+68)
	case "Sliders":
		for i, item := range []struct {
			label, format string
		}{{"UI scale", "%d%%"}, {"Mining range", "%d GU"}} {
			y := r.y + float32(i)*44
			row := rect{r.x, y - 5, r.w, 30}
			a.labelVerticallyCentered(screen, item.label, rect{row.x, row.y, 96, row.h}, .76, primary)
			amount := a.sliderValues[i]
			readout := fmt.Sprintf(item.format, choose(i == 0, int(amount*100), int(amount*800)))
			readoutWidth, _ := a.labelMeasure(readout, .72)
			track, readoutBounds := sliderRowLayout(r, row, float32(readoutWidth))
			a.labelVerticallyCentered(screen, readout, readoutBounds, .72, accent)
			a.fillOn(screen, track, panelAlt)
			a.fillOn(screen, rect{track.x, track.y, track.w * amount, track.h}, accent)
			vector.FillCircle(screen, track.x+track.w*amount, track.y+3, 9, primary, true)
			a.sliders = append(a.sliders, sliderHit{bounds: rect{track.x, track.y - 10, track.w, 26}, index: i})
		}
	case "Steppers":
		for i, item := range []struct{ label, value string }{{"UI scale", "100%"}, {"Text size", "16 px"}} {
			y := r.y + float32(i)*42
			a.label(screen, item.label, r.x, y+7, .76, primary)
			valueText := choose(i == 0, fmt.Sprintf("%d%%", a.stepperValues[i]), fmt.Sprintf("%d px", a.stepperValues[i]))
			for j, value := range []string{"−", valueText, "+"} {
				widths := []float32{34, 72, 34}
				x := r.x + r.w - 148 + float32(j)*38
				if j == 2 {
					x += 38
				}
				control := rect{x, y, widths[j], 32}
				a.fillOn(screen, control, panelAlt)
				a.labelCentered(screen, value, control, .72, choose(j == 1, primary, accent))
				if j != 1 {
					idx, delta := i, choose(j == 0, -1, 1)
					minimum, maximum := choose(i == 0, 75, 12), choose(i == 0, 150, 24)
					disabled := (delta < 0 && a.stepperValues[i] <= minimum) || (delta > 0 && a.stepperValues[i] >= maximum)
					if disabled {
						a.fillOn(screen, control, color.RGBA{R: 23, G: 31, B: 40, A: 255})
						a.labelCentered(screen, value, control, .72, muted)
					} else {
						a.click(control, func() { a.stepperValues[idx] = boundedStepperValue(a.stepperValues[idx], delta, minimum, maximum) })
					}
				}
			}
		}
	case "Capacity bar":
		amount := float64(p.cargo) / float64(p.cargoCapacity)
		bar("CARGO", fmt.Sprintf("%d / %d CU", p.cargo, p.cargoCapacity), amount, choose(amount >= 1, warning, accent), r.y)
		a.label(screen, choose(amount >= 1, "Capacity reached", "Space available"), r.x, r.y+49, .74, choose(amount >= 1, warning, muted))
	case "Loading indicator":
		a.label(screen, "Entering the universe", r.x, r.y, .9, primary)
		active := (a.loadingFrame / 12) % 5
		for i := 0; i < 5; i++ {
			vector.FillCircle(screen, r.x+12+float32(i)*24, r.y+46, 6, choose(i == active, accent, panelAlt), true)
		}
		a.label(screen, "Synchronizing player state", r.x, r.y+63, .72, muted)
	case "Tabs":
		labels := []string{"Overview", "Cargo", "Records"}
		for i, label := range labels {
			tab := rect{r.x + float32(i)*105, r.y, 96, 38}
			a.labelCentered(screen, label, tab, .78, choose(i == a.tab, primary, muted))
			if i == a.tab {
				a.fillOn(screen, rect{tab.x, tab.y + tab.h - 3, tab.w, 3}, accent)
			}
			idx := i
			a.click(tab, func() { a.tab = idx })
		}
		a.label(screen, labels[a.tab]+" selected", r.x, r.y+53, .76, muted)
	case "Side navigation":
		steps := []string{"Station", "Hangar", "Depart"}
		for i, step := range steps {
			stepBounds := rect{r.x + float32(i)*112, r.y, 92, 38}
			a.fillOn(screen, stepBounds, choose(i == a.navStep, panelAlt, color.RGBA{R: 13, G: 21, B: 30, A: 255}))
			a.labelCentered(screen, step, stepBounds, .76, choose(i == a.navStep, accent, muted))
			idx := i
			a.click(stepBounds, func() { a.navStep = idx })
			if i < len(steps)-1 {
				a.label(screen, "›", stepBounds.x+99, stepBounds.y+9, .9, muted)
			}
		}
	case "Breadcrumbs":
		for i, step := range []string{"Station", "Hangar", "Wayfarer"} {
			x := r.x + float32(i)*112
			crumb := rect{x, r.y, 92, 32}
			a.label(screen, step, x, r.y+8, .76, choose(i == a.navStep, primary, muted))
			idx := i
			a.click(crumb, func() { a.navStep = idx; a.feedback = "Opened " + step })
			if i < 2 {
				a.label(screen, "/", x+88, r.y+8, .76, line)
			}
		}
	case "Pagination":
		for i, value := range []string{"‹", "1", "2", "3", "›"} {
			button := rect{r.x + float32(i)*45, r.y, 36, 36}
			selected := i >= 1 && i <= 3 && i == a.page
			disabled := (i == 0 && a.page == 1) || (i == 4 && a.page == 3)
			a.fillOn(screen, button, choose(disabled, color.RGBA{R: 23, G: 31, B: 40, A: 255}, choose(selected, accent, panelAlt)))
			a.labelCentered(screen, value, button, .76, choose(disabled, muted, choose(selected, background, primary)))
			idx := i
			if !disabled {
				a.click(button, func() {
					if idx == 0 {
						a.page = max(1, a.page-1)
					} else if idx == 4 {
						a.page = min(3, a.page+1)
					} else {
						a.page = idx
					}
				})
			}
		}
	case "Back and close":
		for i, value := range []string{"Back", "Close"} {
			button := rect{r.x + float32(i)*124, r.y, 112, 38}
			a.fillOn(screen, button, panelAlt)
			a.drawIcon(screen, rect{button.x + 8, button.y, 30, button.h}, choose(i == 0, iconBack, iconClose), primary)
			a.labelVerticallyCentered(screen, value, rect{button.x + 39, button.y, button.w - 45, button.h}, .76, primary)
			message := choose(i == 0, "Back: returned to previous view", "Close: dismissed current view")
			a.click(button, func() { a.navigationFeedback = message })
		}
		if a.navigationFeedback != "" {
			a.label(screen, a.navigationFeedback, r.x, r.y+53, .7, accent)
		}
	case "Shortcut hints":
		for i, item := range []struct{ key, label string }{{"M", "World map"}, {"Esc", "Close"}} {
			y := r.y + float32(i)*38
			key := rect{r.x, y, 48, 28}
			a.fillOn(screen, key, panelAlt)
			a.labelCentered(screen, item.key, key, .72, accent)
			a.label(screen, item.label, r.x+62, y+5, .76, primary)
			message := item.key + " · " + item.label + " shortcut pressed"
			a.click(rect{r.x, y, 180, 28}, func() { a.shortcutFeedback = message })
		}
		if a.shortcutFeedback != "" {
			a.label(screen, a.shortcutFeedback, r.x, r.y+82, .7, accent)
		}
	case "Panels":
		outer := rect{r.x, r.y, r.w, 76}
		a.fillOn(screen, outer, color.RGBA{R: 13, G: 21, B: 30, A: 255})
		vector.StrokeRect(screen, outer.x, outer.y, outer.w, outer.h, 1, line, false)
		a.label(screen, "Quiet panel", outer.x+12, outer.y+10, .8, primary)
		a.label(screen, "Groups related information without dominating.", outer.x+12, outer.y+38, .72, muted)
	case "Cards":
		for i, item := range []string{"Wayfarer", "Asterite"} {
			card := rect{r.x + float32(i)*174, r.y, 160, 76}
			a.fillOn(screen, card, choose(i == a.selectedCard, color.RGBA{R: 34, G: 57, B: 70, A: 255}, panelAlt))
			a.fillOn(screen, rect{card.x, card.y, 3, card.h}, choose(i == 0, accent, warning))
			a.label(screen, item, card.x+13, card.y+10, .82, primary)
			a.label(screen, choose(i == 0, "Exploration ship", "New discovery"), card.x+13, card.y+39, .7, muted)
			idx := i
			a.click(card, func() { a.selectedCard = idx })
		}
	case "List rows":
		for i, item := range []string{"Crystal Reach", "Ember Drift", "Quiet Expanse"} {
			row := rect{r.x, r.y + float32(i)*27, r.w, 23}
			a.fillOn(screen, row, choose(i == a.selectedRow, panelAlt, color.RGBA{R: 13, G: 21, B: 30, A: 255}))
			a.label(screen, item, row.x+9, row.y+5, .72, choose(i == a.selectedRow, primary, muted))
			a.label(screen, fmt.Sprintf("%d GU", (i+1)*4200), row.x+row.w-64, row.y+5, .68, muted)
			idx := i
			a.click(row, func() { a.selectedRow = idx })
		}
	case "Tooltip":
		icon := rect{r.x + 8, r.y + 8, 22, 22}
		a.drawInfoButton(screen, icon, "Reduces hull loss in deep space.")
		a.labelVerticallyCentered(screen, "Hover for radiation details · 200 ms delay", rect{r.x + 42, r.y, r.w - 42, 38}, .7, muted)
	case "Scroll container":
		values := []string{"Asterite", "Vesper glass", "Emberstone", "Quiet crystal", "Solar iron"}
		for i := 0; i < 3; i++ {
			value := values[i+a.scrollOffset]
			row := rect{r.x, r.y + float32(i)*27, r.w - 16, 23}
			a.fillOn(screen, row, choose(i == 1, panelAlt, color.RGBA{R: 13, G: 21, B: 30, A: 255}))
			a.label(screen, value, row.x+9, row.y+5, .72, choose(i == 1, primary, muted))
		}
		a.scrollTrack = rect{r.x + r.w - 20, r.y, 20, 77}
		visualTrack := rect{a.scrollTrack.x + 6, a.scrollTrack.y, 8, a.scrollTrack.h}
		a.fillPill(screen, visualTrack, panelAlt)
		thumb := a.scrollThumb()
		a.fillPill(screen, rect{thumb.x + 6, thumb.y, 8, thumb.h}, accent)
		a.scrollBounds = rect{r.x, r.y, r.w, 81}
	case "Collapsible section":
		header := rect{r.x, r.y, r.w, 34}
		a.fillOn(screen, header, panelAlt)
		centerY := header.y + header.h/2
		if a.collapsed {
			vector.StrokeLine(screen, header.x+14, centerY-6, header.x+20, centerY, 2, accent, true)
			vector.StrokeLine(screen, header.x+20, centerY, header.x+14, centerY+6, 2, accent, true)
		} else {
			vector.StrokeLine(screen, header.x+12, centerY-3, header.x+18, centerY+3, 2, accent, true)
			vector.StrokeLine(screen, header.x+18, centerY+3, header.x+24, centerY-3, 2, accent, true)
		}
		a.labelVerticallyCentered(screen, "Advanced statistics", rect{header.x + 34, header.y, 170, header.h}, .76, primary)
		a.labelCentered(screen, choose(a.collapsed, "COLLAPSED", "EXPANDED"), rect{header.x + header.w - 88, header.y, 78, header.h}, .62, muted)
		a.click(header, func() { a.collapsed = !a.collapsed })
		if !a.collapsed {
			a.label(screen, "Mining range", r.x+14, r.y+47, .72, muted)
			a.label(screen, "420 GU", r.x+r.w-64, r.y+47, .72, primary)
		}
	case "Comparison rows":
		a.label(screen, "STAT", r.x, r.y, .68, muted)
		a.label(screen, "CURRENT", r.x+r.w-152, r.y, .68, muted)
		a.label(screen, "OTHER", r.x+r.w-70, r.y, .68, muted)
		for i, item := range []struct{ label, current, other string }{{"Cargo", "24", "40"}, {"Speed", "82", "64"}} {
			y := r.y + 24 + float32(i)*29
			a.label(screen, item.label, r.x, y, .74, primary)
			a.label(screen, item.current, r.x+r.w-135, y, .74, accent)
			a.label(screen, item.other, r.x+r.w-57, y, .74, primary)
		}
	case "Text field":
		a.drawEditableTextField(screen, rect{r.x, r.y, r.w, 40}, fieldWaypoint, "Waypoint", "Name this waypoint…")
		a.drawEditableTextField(screen, rect{r.x, r.y + 50, r.w, 40}, fieldName, "Name", "Name this waypoint…")
		a.drawEditableTextField(screen, rect{r.x, r.y + 100, r.w, 40}, fieldUnlabelled, "", "Unlabelled waypoint…")
	case "Chat input":
		field := rect{r.x, r.y, r.w - 88, 40}
		a.drawEditableTextField(screen, field, fieldChat, "Chat", "Share a discovery…")
		send := rect{field.x + field.w + 8, field.y, 80, 40}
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
		anchor := rect{r.x, r.y, 132, 36}
		a.fillOn(screen, anchor, panelAlt)
		a.labelCentered(screen, "Sort: "+choices[a.popoverChoice], anchor, .72, primary)
		a.click(anchor, func() { a.popoverOpen = !a.popoverOpen })
		if a.popoverOpen {
			popover := rect{anchor.x + anchor.w + 6, r.y, 164, 76}
			a.popoverBounds = rect{anchor.x, anchor.y, popover.x + popover.w - anchor.x, max(anchor.h, popover.h)}
			a.fillOn(screen, popover, color.RGBA{R: 27, G: 40, B: 53, A: 255})
			for i, value := range choices {
				item := rect{popover.x, popover.y + float32(i)*34, popover.w, 34}
				if i == a.popoverChoice {
					a.fillOn(screen, item, panelAlt)
				}
				a.labelVerticallyCentered(screen, value, rect{item.x + 12, item.y, item.w - 24, item.h}, .76, choose(i == a.popoverChoice, accent, primary))
				choice, choiceIndex := value, i
				a.click(item, func() { a.popoverChoice = choiceIndex; a.feedback = "Sorted by " + choice; a.popoverOpen = false })
			}
		}
	case "Modal":
		modal := rect{r.x, r.y, min(350, r.w), 84}
		if !a.modalOpen {
			trigger := rect{r.x, r.y, 142, 36}
			a.drawButton(screen, trigger, "Return to station", false)
			a.click(trigger, func() { a.modalOpen = true; a.popoverOpen = false; a.focusedField = -1 })
		} else {
			a.fillOn(screen, modal, color.RGBA{R: 27, G: 40, B: 53, A: 255})
			a.label(screen, "Return to station?", modal.x+12, modal.y+8, .8, primary)
			a.label(screen, "Current autopilot will be cancelled.", modal.x+12, modal.y+30, .66, muted)
			cancel := rect{modal.x + modal.w - 154, modal.y + 53, 66, 24}
			confirm := rect{modal.x + modal.w - 82, modal.y + 53, 70, 24}
			a.drawButton(screen, cancel, "Cancel", false)
			a.drawButton(screen, confirm, "Return", true)
			a.clickModal(cancel, func() { a.modalOpen = false })
			a.clickModal(confirm, func() { a.modalOpen = false; a.feedback = "Return confirmed" })
			close := rect{modal.x + modal.w - 34, modal.y + 8, 26, 26}
			a.labelCentered(screen, "×", close, .8, primary)
			a.clickModal(close, func() { a.modalOpen = false })
		}
	case "Notifications":
		a.label(screen, "Top-right overlay · newest first", r.x, r.y, .68, muted)
		visible := 0
		for i, notice := range []struct {
			text string
			clr  color.RGBA
		}{{"NEW DISCOVERY · Asterite", accent}, {"CARGO FULL · Return to station", warning}} {
			if !a.notices[i] {
				continue
			}
			toast := rect{r.x + r.w - 286, r.y + 22 + float32(visible)*31, 286, 26}
			a.fillOn(screen, toast, color.RGBA{R: 27, G: 40, B: 53, A: 255})
			a.fillOn(screen, rect{toast.x, toast.y, 3, toast.h}, notice.clr)
			a.labelVerticallyCentered(screen, notice.text, rect{toast.x + 11, toast.y, toast.w - 43, toast.h}, .66, notice.clr)
			close := rect{toast.x + toast.w - 28, toast.y, 28, toast.h}
			a.labelCentered(screen, "×", close, .76, primary)
			vector.StrokeLine(screen, close.x, close.y+5, close.x, close.y+close.h-5, 1, line, false)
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
		a.label(screen, fmt.Sprintf("Missing specimen: %s (%d)", name, index), r.x, r.y, .8, danger)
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
	return rect{trackX, row.y + 13, max(24, trackRight-trackX), 6}, readout
}

func (a *App) fillPill(screen *ebiten.Image, bounds rect, clr color.RGBA) {
	if bounds.w >= bounds.h {
		radius := bounds.h / 2
		vector.FillRect(screen, bounds.x+radius, bounds.y, bounds.w-2*radius, bounds.h, clr, true)
		vector.FillCircle(screen, bounds.x+radius, bounds.y+radius, radius, clr, true)
		vector.FillCircle(screen, bounds.x+bounds.w-radius, bounds.y+radius, radius, clr, true)
		return
	}
	radius := bounds.w / 2
	vector.FillRect(screen, bounds.x, bounds.y+radius, bounds.w, bounds.h-2*radius, clr, true)
	vector.FillCircle(screen, bounds.x+radius, bounds.y+radius, radius, clr, true)
	vector.FillCircle(screen, bounds.x+radius, bounds.y+bounds.h-radius, radius, clr, true)
}

type iconKind uint8

const (
	iconBack iconKind = iota
	iconAdd
	iconHelp
	iconClose
	iconMenu
)

var foundationIconKinds = [...]iconKind{iconBack, iconAdd, iconHelp, iconClose, iconMenu}

func (a *App) drawIcon(screen *ebiten.Image, bounds rect, kind iconKind, clr color.RGBA) {
	cx, cy := bounds.x+bounds.w/2, bounds.y+bounds.h/2
	const stroke = float32(2)
	switch kind {
	case 0:
		vector.StrokeLine(screen, cx-7, cy, cx+7, cy, stroke, clr, true)
		vector.StrokeLine(screen, cx-7, cy, cx-1, cy-6, stroke, clr, true)
		vector.StrokeLine(screen, cx-7, cy, cx-1, cy+6, stroke, clr, true)
	case 1:
		vector.StrokeLine(screen, cx-7, cy, cx+7, cy, stroke, clr, true)
		vector.StrokeLine(screen, cx, cy-7, cx, cy+7, stroke, clr, true)
	case iconHelp:
		// A ring makes Help unmistakable beside the unframed Close glyph.
		// The question mark uses the same measured centering as control labels.
		vector.StrokeCircle(screen, cx, cy, 9, 1.5, clr, true)
		a.labelCentered(screen, "?", bounds, .76, clr)
	case iconClose:
		vector.StrokeLine(screen, cx-6, cy-6, cx+6, cy+6, stroke, clr, true)
		vector.StrokeLine(screen, cx+6, cy-6, cx-6, cy+6, stroke, clr, true)
	case iconMenu:
		for offset := float32(-6); offset <= 6; offset += 6 {
			vector.StrokeLine(screen, cx-7, cy+offset, cx+7, cy+offset, stroke, clr, true)
		}
	}
}
