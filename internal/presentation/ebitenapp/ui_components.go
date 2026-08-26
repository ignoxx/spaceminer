package ebitenapp

import (
	"image/color"

	"github.com/hajimehoshi/ebiten/v2"
	text "github.com/hajimehoshi/ebiten/v2/text/v2"
	"github.com/hajimehoshi/ebiten/v2/vector"
)

// uiAlignment describes how a component lays out its text inside its bounds.
// Components use centered content by default so a label's position does not
// depend on the number of characters it contains.
type uiAlignment uint8

const (
	uiAlignStart uiAlignment = iota
	uiAlignCenter
	uiAlignEnd
)

type uiPanelStyle struct {
	Fill        color.RGBA
	Stroke      color.RGBA
	StrokeWidth float32
}

func newUIPanelStyle(fill, stroke color.RGBA) uiPanelStyle {
	return uiPanelStyle{Fill: fill, Stroke: stroke, StrokeWidth: 3}
}

func drawUIPanel(screen *ebiten.Image, bounds rectangle, style uiPanelStyle) {
	vector.FillRect(screen, bounds.x, bounds.y, bounds.width, bounds.height, style.Fill, false)
	if style.StrokeWidth > 0 {
		vector.StrokeRect(screen, bounds.x, bounds.y, bounds.width, bounds.height, style.StrokeWidth, style.Stroke, true)
	}
}

// drawUIModalBackdrop gives full-screen UI surfaces a shared focus treatment.
// It keeps the world visible as context while preventing live HUD text and
// station chrome from competing with the active modal.
func drawUIModalBackdrop(screen *ebiten.Image, width, height float32) {
	vector.FillRect(screen, 0, 0, width, height, color.RGBA{R: 1, G: 7, B: 13, A: 178}, false)
}

type uiButtonState uint8

const (
	uiButtonEnabled uiButtonState = iota
	uiButtonDisabled
	uiButtonSelected
)

type uiButtonStyle struct {
	EnabledFill    color.RGBA
	DisabledFill   color.RGBA
	SelectedFill   color.RGBA
	EnabledText    color.RGBA
	DisabledText   color.RGBA
	SelectedText   color.RGBA
	EnabledStroke  color.RGBA
	DisabledStroke color.RGBA
	SelectedStroke color.RGBA
	StrokeWidth    float32
	LabelScale     float64
	Padding        float32
	Horizontal     uiAlignment
	Vertical       uiAlignment
}

func newUIButtonStyle(p uiPalette) uiButtonStyle {
	disabledFill := color.RGBA{R: 35, G: 50, B: 62, A: 255}
	return uiButtonStyle{
		EnabledFill:    p.cyanSoft,
		DisabledFill:   disabledFill,
		SelectedFill:   disabledFill,
		EnabledText:    p.text,
		DisabledText:   p.muted,
		SelectedText:   p.cyan,
		EnabledStroke:  p.cyan,
		DisabledStroke: disabledFill,
		SelectedStroke: p.cyan,
		StrokeWidth:    0,
		LabelScale:     .92,
		Padding:        12,
		Horizontal:     uiAlignCenter,
		Vertical:       uiAlignCenter,
	}
}

type uiButton struct {
	Bounds rectangle
	Label  string
	State  uiButtonState
	Scale  float64
	Style  uiButtonStyle
}

func newUIButton(bounds rectangle, label string, enabled bool, p uiPalette, scale float64) uiButton {
	state := uiButtonDisabled
	if enabled {
		state = uiButtonEnabled
	}
	return uiButton{
		Bounds: bounds,
		Label:  label,
		State:  state,
		Scale:  scale,
		Style:  newUIButtonStyle(p),
	}
}

func newUISelectedButton(bounds rectangle, label string, p uiPalette, scale float64) uiButton {
	button := newUIButton(bounds, label, false, p, scale)
	button.State = uiButtonSelected
	return button
}

func drawUIButton(screen *ebiten.Image, button uiButton) {
	fill, stroke, textColor := button.Style.DisabledFill, button.Style.DisabledStroke, button.Style.DisabledText
	switch button.State {
	case uiButtonEnabled:
		fill, stroke, textColor = button.Style.EnabledFill, button.Style.EnabledStroke, button.Style.EnabledText
	case uiButtonSelected:
		fill, stroke, textColor = button.Style.SelectedFill, button.Style.SelectedStroke, button.Style.SelectedText
	}
	vector.FillRect(screen, button.Bounds.x, button.Bounds.y, button.Bounds.width, button.Bounds.height, fill, false)
	if button.Style.StrokeWidth > 0 {
		vector.StrokeRect(screen, button.Bounds.x, button.Bounds.y, button.Bounds.width, button.Bounds.height, button.Style.StrokeWidth, stroke, true)
	}

	labelScale := button.Scale * button.Style.LabelScale
	maxWidth := float64(max(1, button.Bounds.width-2*button.Style.Padding))
	labelScale = fitUITextScale(button.Label, labelScale, maxWidth)
	drawUITextInRect(screen, button.Label, button.Bounds, labelScale, textColor, button.Style.Horizontal, button.Style.Vertical)
}

// button is the shared construction used by every clickable UI action. Keep
// the call site small while retaining a complete style/spec seam in
// uiButtonStyle for screens that need a deliberate visual variant.
func button(screen *ebiten.Image, bounds rectangle, label string, enabled bool, p uiPalette, scale float64) {
	drawUIButton(screen, newUIButton(bounds, label, enabled, p, scale))
}

func selectedButton(screen *ebiten.Image, bounds rectangle, label string, p uiPalette, scale float64) {
	drawUIButton(screen, newUISelectedButton(bounds, label, p, scale))
}

func fitUITextScale(value string, desiredScale, maxWidth float64) float64 {
	if value == "" || desiredScale <= 0 || maxWidth <= 0 {
		return desiredScale
	}
	width, _ := text.Measure(value, activeFontRuntime.face(desiredScale), 0)
	if width <= maxWidth || width <= 0 {
		return desiredScale
	}
	return desiredScale * maxWidth / width
}

func drawUITextInRect(screen *ebiten.Image, value string, bounds rectangle, scale float64, clr color.RGBA, horizontal, vertical uiAlignment) {
	if value == "" || scale <= 0 {
		return
	}
	scale = fitUITextScaleToRect(value, scale, bounds)
	width, height := text.Measure(value, activeFontRuntime.face(scale), 0)
	x, y := uiTextOrigin(bounds, width, height, horizontal, vertical)
	drawText(screen, value, x, y, scale, clr)
}

func fitUITextScaleToRect(value string, desiredScale float64, bounds rectangle) float64 {
	if value == "" || desiredScale <= 0 || bounds.width <= 0 || bounds.height <= 0 {
		return desiredScale
	}
	scale := fitUITextScale(value, desiredScale, float64(bounds.width))
	_, height := text.Measure(value, activeFontRuntime.face(scale), 0)
	if height > float64(bounds.height) && height > 0 {
		scale *= float64(bounds.height) / height
	}
	return scale
}

func uiTextOrigin(bounds rectangle, width, height float64, horizontal, vertical uiAlignment) (float64, float64) {
	x := float64(bounds.x)
	y := float64(bounds.y)
	switch horizontal {
	case uiAlignCenter:
		x += (float64(bounds.width) - width) / 2
	case uiAlignEnd:
		x += float64(bounds.width) - width
	}
	switch vertical {
	case uiAlignCenter:
		y += (float64(bounds.height) - height) / 2
	case uiAlignEnd:
		y += float64(bounds.height) - height
	}
	return x, y
}

type uiTabs struct {
	Bounds   rectangle
	Labels   []string
	Selected int
	Scale    float64
	Style    uiTabsStyle
}

type uiTabsStyle struct {
	ActiveText      color.RGBA
	InactiveText    color.RGBA
	Indicator       color.RGBA
	IndicatorHeight float32
}

func newUITabsStyle(p uiPalette) uiTabsStyle {
	return uiTabsStyle{
		ActiveText:      p.text,
		InactiveText:    p.muted,
		Indicator:       p.cyan,
		IndicatorHeight: 3,
	}
}

func (tabs uiTabs) Rects() []rectangle {
	if len(tabs.Labels) == 0 {
		return nil
	}
	width := tabs.Bounds.width / float32(len(tabs.Labels))
	result := make([]rectangle, len(tabs.Labels))
	for i := range tabs.Labels {
		result[i] = rectangle{
			x:      tabs.Bounds.x + float32(i)*width,
			y:      tabs.Bounds.y,
			width:  width,
			height: tabs.Bounds.height,
		}
	}
	return result
}

func drawUITabs(screen *ebiten.Image, tabs uiTabs) []rectangle {
	rects := tabs.Rects()
	for i, bounds := range rects {
		if i == tabs.Selected {
			vector.FillRect(screen, bounds.x, bounds.y+bounds.height-tabs.Style.IndicatorHeight, bounds.width-6, tabs.Style.IndicatorHeight, tabs.Style.Indicator, false)
		}
		clr := tabs.Style.InactiveText
		if i == tabs.Selected {
			clr = tabs.Style.ActiveText
		}
		drawUITextInRect(screen, tabs.Labels[i], bounds, tabs.Scale, clr, uiAlignCenter, uiAlignCenter)
	}
	return rects
}

type uiScrollBarStyle struct {
	Track          color.RGBA
	Thumb          color.RGBA
	Width          float32
	Inset          float32
	MinThumbHeight float32
	Reverse        bool
}

func newUIScrollBarStyle(p uiPalette) uiScrollBarStyle {
	return uiScrollBarStyle{
		Track:          p.cyanSoft,
		Thumb:          p.cyan,
		Width:          3,
		Inset:          4,
		MinThumbHeight: 28,
	}
}

func drawUIScrollBar(screen *ebiten.Image, viewport rectangle, state scrollState, style uiScrollBarStyle) {
	track, thumb, ok := uiScrollBarGeometry(viewport, state, style)
	if !ok {
		return
	}
	vector.FillRect(screen, track.x, track.y, track.width, track.height, style.Track, false)
	vector.FillRect(screen, thumb.x, thumb.y, thumb.width, thumb.height, style.Thumb, false)
}

func uiScrollBarGeometry(viewport rectangle, state scrollState, style uiScrollBarStyle) (track, thumb rectangle, ok bool) {
	if !state.NeedsScroll() || viewport.height <= 0 {
		return rectangle{}, rectangle{}, false
	}
	track = rectangle{
		x:      viewport.x + viewport.width - style.Width - 1,
		y:      viewport.y + style.Inset,
		width:  style.Width,
		height: max(10, viewport.height-2*style.Inset),
	}
	thumbHeight := min(track.height, max(style.MinThumbHeight, track.height*viewport.height/state.contentHeight))
	progress := state.Offset() / state.maxOffset()
	if style.Reverse {
		progress = 1 - progress
	}
	thumbY := track.y + (track.height-thumbHeight)*progress
	thumb = rectangle{x: track.x - 2, y: thumbY, width: track.width + 4, height: thumbHeight}
	return track, thumb, true
}

type uiViewportStyle struct {
	Panel     uiPanelStyle
	ScrollBar uiScrollBarStyle
}

func newUIViewportStyle(p uiPalette) uiViewportStyle {
	fill := color.RGBA{R: 4, G: 13, B: 26, A: 180}
	panel := newUIPanelStyle(fill, p.cyanSoft)
	panel.StrokeWidth = 1
	return uiViewportStyle{Panel: panel, ScrollBar: newUIScrollBarStyle(p)}
}

func drawUIViewport(screen *ebiten.Image, bounds rectangle, state scrollState, style uiViewportStyle) {
	drawUIPanel(screen, bounds, style.Panel)
	drawUIScrollBar(screen, bounds, state, style.ScrollBar)
}

type uiListRowStyle struct {
	Fill         color.RGBA
	SelectedFill color.RGBA
}

func newUIListRowStyle(p uiPalette, alpha uint8) uiListRowStyle {
	fill := p.space
	fill.A = alpha
	selected := p.cyanSoft
	selected.A = alpha
	return uiListRowStyle{Fill: fill, SelectedFill: selected}
}

func drawUIListRow(screen *ebiten.Image, bounds rectangle, selected bool, style uiListRowStyle) {
	fill := style.Fill
	if selected {
		fill = style.SelectedFill
	}
	vector.FillRect(screen, bounds.x, bounds.y, bounds.width, bounds.height, fill, false)
}

// uiRowStack is the shared vertical layout for compact rows. It keeps a
// variable number of rows inside a column by reducing row height before it
// ever allows a row to escape the column boundary.
type uiRowStack struct {
	Bounds      rectangle
	Count       int
	TopInset    float32
	BottomInset float32
	Gap         float32
	MaxHeight   float32
}

func (stack uiRowStack) Rects() []rectangle {
	if stack.Count <= 0 || stack.Bounds.width <= 0 || stack.Bounds.height <= 0 {
		return nil
	}
	top := max(0, stack.TopInset)
	bottom := max(0, stack.BottomInset)
	gap := max(0, stack.Gap)
	available := stack.Bounds.height - top - bottom - gap*float32(stack.Count-1)
	if available <= 0 {
		return nil
	}
	height := available / float32(stack.Count)
	if stack.MaxHeight > 0 {
		height = min(height, stack.MaxHeight)
	}
	result := make([]rectangle, stack.Count)
	for i := range result {
		result[i] = rectangle{
			x:      stack.Bounds.x,
			y:      stack.Bounds.y + top + float32(i)*(height+gap),
			width:  stack.Bounds.width,
			height: height,
		}
	}
	return result
}

type uiSettingRowStyle struct {
	Fill                 color.RGBA
	Accent               color.RGBA
	LabelText            color.RGBA
	ValueText            color.RGBA
	ListeningStroke      color.RGBA
	MeterTrack           color.RGBA
	MeterFill            color.RGBA
	AccentWidth          float32
	Padding              float32
	ValueGap             float32
	ValueWidthRatio      float32
	MeterHeight          float32
	SliderThumbRadius    float32
	ListeningStrokeWidth float32
	LabelScale           float64
	ValueScale           float64
}

func newUISettingRowStyle(p uiPalette) uiSettingRowStyle {
	fill := p.space
	fill.A = 178
	return uiSettingRowStyle{
		Fill:                 fill,
		Accent:               p.cyanSoft,
		LabelText:            p.muted,
		ValueText:            p.text,
		ListeningStroke:      p.amber,
		MeterTrack:           p.cyanSoft,
		MeterFill:            p.cyan,
		AccentWidth:          2,
		Padding:              10,
		ValueGap:             8,
		ValueWidthRatio:      .38,
		MeterHeight:          4,
		SliderThumbRadius:    5,
		ListeningStrokeWidth: 2,
		LabelScale:           .61,
		ValueScale:           .74,
	}
}

type uiSettingRow struct {
	Bounds        rectangle
	Label         string
	Value         string
	Scale         float64
	MeterFraction float64
	HasMeter      bool
	HasSlider     bool
	Listening     bool
	Style         uiSettingRowStyle
}

func newUISettingRow(bounds rectangle, label, value string, p uiPalette, scale float64) uiSettingRow {
	return uiSettingRow{
		Bounds: bounds,
		Label:  label,
		Value:  value,
		Scale:  scale,
		Style:  newUISettingRowStyle(p),
	}
}

func (row uiSettingRow) textBounds() (label, value rectangle) {
	bounds := row.Bounds
	padding := min(max(0, row.Style.Padding), bounds.width/2)
	gap := max(0, row.Style.ValueGap)
	available := max(1, bounds.width-2*padding-gap)
	valueWidth := min(available*.46, max(1, available*row.Style.ValueWidthRatio))
	labelWidth := max(1, available-valueWidth)
	label = rectangle{x: bounds.x + padding, y: bounds.y, width: labelWidth, height: bounds.height}
	value = rectangle{x: label.x + label.width + gap, y: bounds.y, width: valueWidth, height: bounds.height}
	return label, value
}

func uiSettingTrackBounds(bounds rectangle, style uiSettingRowStyle) rectangle {
	padding := min(max(0, style.Padding), bounds.width/2)
	height := min(max(1, style.MeterHeight), bounds.height)
	return rectangle{
		x:      bounds.x + padding,
		y:      bounds.y + bounds.height - height - 4,
		width:  max(1, bounds.width-2*padding),
		height: height,
	}
}

func drawUISettingRow(screen *ebiten.Image, row uiSettingRow) {
	if row.Bounds.width <= 0 || row.Bounds.height <= 0 {
		return
	}
	style := row.Style
	vector.FillRect(screen, row.Bounds.x, row.Bounds.y, row.Bounds.width, row.Bounds.height, style.Fill, false)
	vector.FillRect(screen, row.Bounds.x, row.Bounds.y, min(style.AccentWidth, row.Bounds.width), row.Bounds.height, style.Accent, false)

	labelBounds, valueBounds := row.textBounds()
	drawUITextInRect(screen, row.Label, labelBounds, row.Scale*style.LabelScale, style.LabelText, uiAlignStart, uiAlignCenter)
	drawUITextInRect(screen, row.Value, valueBounds, row.Scale*style.ValueScale, style.ValueText, uiAlignEnd, uiAlignCenter)

	if row.HasMeter {
		fraction := max(0, min(1, row.MeterFraction))
		track := uiSettingTrackBounds(row.Bounds, style)
		vector.FillRect(screen, track.x, track.y, track.width, track.height, style.MeterTrack, false)
		vector.FillRect(screen, track.x, track.y, track.width*float32(fraction), track.height, style.MeterFill, false)
		if row.HasSlider {
			thumbX := track.x + track.width*float32(fraction)
			thumbY := track.y + track.height/2
			vector.FillCircle(screen, thumbX, thumbY, style.SliderThumbRadius, style.MeterFill, true)
			vector.StrokeCircle(screen, thumbX, thumbY, style.SliderThumbRadius+1.2, 1, style.ValueText, true)
		}
	}
	if row.Listening {
		vector.StrokeRect(screen, row.Bounds.x, row.Bounds.y, row.Bounds.width, row.Bounds.height, style.ListeningStrokeWidth, style.ListeningStroke, false)
	}
}
