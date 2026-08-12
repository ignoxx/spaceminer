package htmluiprototype

import (
	"bytes"
	"image"
	"image/color"
	"math"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/hajimehoshi/ebiten/v2"
	text "github.com/hajimehoshi/ebiten/v2/text/v2"
	"github.com/hajimehoshi/ebiten/v2/vector"
	"golang.org/x/image/font/gofont/gobold"
	"golang.org/x/image/font/gofont/gomono"
	"golang.org/x/image/font/gofont/goregular"
)

type fontBook struct {
	regular *text.GoTextFaceSource
	bold    *text.GoTextFaceSource
	mono    *text.GoTextFaceSource
}

func newFontBook() *fontBook {
	return &fontBook{regular: mustFaceSource(goregular.TTF), bold: mustFaceSource(gobold.TTF), mono: mustFaceSource(gomono.TTF)}
}

func mustFaceSource(data []byte) *text.GoTextFaceSource {
	source, err := text.NewGoTextFaceSource(bytes.NewReader(data))
	if err != nil {
		panic(err)
	}
	return source
}

func (f *fontBook) face(node *Node, size float32) *text.GoTextFace {
	source := f.regular
	if node.Style.FontWeight >= 600 {
		source = f.bold
	}
	if strings.Contains(strings.ToLower(node.Style.FontFamily), "mono") {
		source = f.mono
	}
	return &text.GoTextFace{Source: source, Size: float64(max(float32(6), size))}
}

type Renderer struct {
	Fonts       *fontBook
	ViewportW   float32
	ViewportH   float32
	Focused     *Node
	Selection   Selection
	DebugBounds bool
	now         time.Time
}

type Selection struct{ Anchor, Caret int }

func NewRenderer() *Renderer { return &Renderer{Fonts: newFontBook()} }

func (r *Renderer) fontSize(node *Node) float32 {
	parent := float32(16)
	if node.Parent != nil {
		parent = r.fontSize(node.Parent)
	}
	value := resolveLength(node.Style.FontSize, parent, r.ViewportW, parent)
	if math.IsNaN(float64(value)) {
		return parent
	}
	return value
}

func (r *Renderer) Measure(node *Node, maxWidth float32) (float32, float32) {
	fontSize := r.fontSize(node)
	if node.Tag == "progress" || node.Tag == "meter" {
		width := resolveLength(node.Style.Width, maxWidth, r.ViewportW, fontSize)
		if math.IsNaN(float64(width)) {
			width = 120
		}
		height := resolveLength(node.Style.Height, r.ViewportH, r.ViewportH, fontSize)
		if math.IsNaN(float64(height)) {
			height = 8
		}
		return width, height
	}
	value, placeholder := nodeDisplayText(node)
	if value == "" {
		value = placeholder
	}
	value = transformText(value, node.Style.TextTransform)
	if node.Tag == "input" || node.Tag == "select" {
		face := r.Fonts.face(node, fontSize)
		width, height := text.Measure(value, face, 0)
		return max(float32(120), float32(width)+8), max(fontSize*1.35, float32(height))
	}
	lines := r.wrap(node, value, maxWidth)
	face := r.Fonts.face(node, fontSize)
	width := float64(0)
	for _, line := range lines {
		measured, _ := text.Measure(line, face, 0)
		width = max(width, measured+r.letterSpacing(node, line))
	}
	lineHeight := fontSize * max(float32(1), node.Style.LineHeight)
	return min(maxWidth, float32(width)), max(lineHeight, float32(len(lines))*lineHeight)
}

func (r *Renderer) Paint(screen *ebiten.Image, doc *Document, now time.Time) {
	r.now = now
	r.paintNode(screen, doc.Root)
}

func (r *Renderer) paintNode(screen *ebiten.Image, node *Node) {
	if node.Style.Display == displayNone || !node.Style.Visibility || node.Box.W <= 0 || node.Box.H <= 0 {
		return
	}
	if node.Tag != "body" && node.Kind == elementNode {
		r.paintSurface(screen, node)
	}
	if node.Tag == "progress" || node.Tag == "meter" {
		r.paintProgress(screen, node)
	}
	if node.Tag == "input" {
		r.paintInput(screen, node)
	}
	if node.Tag == "select" {
		r.paintSelect(screen, node)
	}
	if node.Kind == textNode {
		r.paintText(screen, node, node.Text, false)
	}
	if r.DebugBounds && node.Tag != "body" {
		vector.StrokeRect(screen, node.Box.X, node.Box.Y, node.Box.W, node.Box.H, 1, color.NRGBA{R: 255, G: 183, B: 77, A: 130}, false)
	}

	children := append([]*Node(nil), node.Children...)
	sort.SliceStable(children, func(i, j int) bool { return children[i].Style.ZIndex < children[j].Style.ZIndex })
	childScreen := screen
	if node.Style.OverflowX != overflowVisible || node.Style.OverflowY != overflowVisible {
		bounds := screen.Bounds().Intersect(rectangle(node.Box.ContentX, node.Box.ContentY, node.Box.ContentW, node.Box.ContentH))
		if bounds.Empty() {
			return
		}
		childScreen = screen.SubImage(bounds).(*ebiten.Image)
	}
	for _, child := range children {
		if node.ScrollY != 0 {
			offsetTree(child, 0, -node.ScrollY)
			r.paintNode(childScreen, child)
			offsetTree(child, 0, node.ScrollY)
		} else {
			r.paintNode(childScreen, child)
		}
	}
}

func (r *Renderer) paintSurface(screen *ebiten.Image, node *Node) {
	b := node.Box
	radius := max(float32(0), resolveLength(node.Style.BorderRadius, min(b.W, b.H), r.ViewportW, r.fontSize(node)))
	opacity := max(float32(0), min(float32(1), node.Style.Opacity))
	if node.Style.Shadow.Color.A > 0 && (node.Style.Shadow.Blur > 0 || node.Style.Shadow.X != 0 || node.Style.Shadow.Y != 0) {
		layers := max(2, min(5, int(node.Style.Shadow.Blur/7)))
		for i := layers; i >= 1; i-- {
			t := float32(i) / float32(layers)
			spread := node.Style.Shadow.Spread + node.Style.Shadow.Blur*t*.55
			shadow := withAlpha(node.Style.Shadow.Color, opacity*(1-t*.72)/float32(layers)*2.4)
			fillRoundedRect(screen, b.X+node.Style.Shadow.X-spread, b.Y+node.Style.Shadow.Y-spread, b.W+spread*2, b.H+spread*2, radius+spread, shadow)
		}
	}
	borderWidth := max(float32(0), resolveLength(node.Style.Border.Width, b.W, r.ViewportW, r.fontSize(node)))
	leftWidth := max(borderWidth, max(float32(0), resolveLength(node.Style.BorderLeft.Width, b.W, r.ViewportW, r.fontSize(node))))
	if borderWidth > 0 && node.Style.Border.Color.A > 0 {
		strokeRoundedRect(screen, b.X+borderWidth/2, b.Y+borderWidth/2, b.W-borderWidth, b.H-borderWidth, max(float32(0), radius-borderWidth/2), borderWidth, withAlpha(node.Style.Border.Color, opacity))
	}
	inset := float32(0)
	if node.Style.Gradient.Enabled {
		fillRoundedGradient(screen, b.X+inset, b.Y+inset, b.W-2*inset, b.H-2*inset, max(0, radius-inset), withAlpha(node.Style.Gradient.From, opacity), withAlpha(node.Style.Gradient.To, opacity), node.Style.Gradient.Angle)
	} else if node.Style.Background.A > 0 {
		fillRoundedRect(screen, b.X+inset, b.Y+inset, b.W-2*inset, b.H-2*inset, max(0, radius-inset), withAlpha(node.Style.Background, opacity))
	}
	if leftWidth > 0 && node.Style.BorderLeft.Color.A > 0 {
		vector.FillRect(screen, b.X, b.Y+radius*.5, leftWidth, max(float32(0), b.H-radius), withAlpha(node.Style.BorderLeft.Color, opacity), true)
	}
	if node.Tag == "input" && node.Attr("type") == "checkbox" {
		r.paintCheckbox(screen, node)
	}
	if node.Tag == "input" && node.Attr("type") == "range" {
		r.paintRange(screen, node)
	}
}

func (r *Renderer) paintText(screen *ebiten.Image, node *Node, value string, verticallyCenter bool) {
	value = transformText(value, node.Style.TextTransform)
	if value == "" {
		return
	}
	fontSize := r.fontSize(node)
	lines := r.wrap(node, value, node.Box.ContentW)
	lineHeight := fontSize * max(float32(1), node.Style.LineHeight)
	totalHeight := lineHeight * float32(len(lines))
	y := node.Box.ContentY
	if verticallyCenter {
		y += (node.Box.ContentH - totalHeight) / 2
	}
	for _, line := range lines {
		face := r.Fonts.face(node, fontSize)
		width, _ := text.Measure(line, face, 0)
		visualWidth := float32(width + r.letterSpacing(node, line))
		x := node.Box.ContentX
		switch node.Style.TextAlign {
		case alignCenter:
			x += (node.Box.ContentW - visualWidth) / 2
		case alignEnd:
			x += node.Box.ContentW - visualWidth
		}
		r.drawLine(screen, node, line, x, y, node.Style.Color)
		y += lineHeight
	}
}

func (r *Renderer) drawLine(screen *ebiten.Image, node *Node, line string, x, y float32, clr color.NRGBA) {
	face := r.Fonts.face(node, r.fontSize(node))
	spacing := resolveLength(node.Style.LetterSpacing, r.fontSize(node), r.ViewportW, r.fontSize(node))
	if math.IsNaN(float64(spacing)) || spacing == 0 {
		op := &text.DrawOptions{}
		op.GeoM.Translate(float64(x), float64(y))
		op.ColorScale.ScaleWithColor(clr)
		text.Draw(screen, line, face, op)
		return
	}
	for len(line) > 0 {
		_, size := utf8.DecodeRuneInString(line)
		glyph := line[:size]
		op := &text.DrawOptions{}
		op.GeoM.Translate(float64(x), float64(y))
		op.ColorScale.ScaleWithColor(clr)
		text.Draw(screen, glyph, face, op)
		x += float32(text.Advance(glyph, face)) + spacing
		line = line[size:]
	}
}

func (r *Renderer) paintInput(screen *ebiten.Image, node *Node) {
	typeName := node.Attr("type")
	if typeName == "checkbox" || typeName == "range" {
		return
	}
	value, placeholder := nodeDisplayText(node)
	showingPlaceholder := value == ""
	if showingPlaceholder {
		value = placeholder
	}
	original := node.Style.Color
	if showingPlaceholder {
		node.Style.Color = color.NRGBA{R: original.R, G: original.G, B: original.B, A: min(original.A, 118)}
	}
	r.paintText(screen, node, value, true)
	node.Style.Color = original
	if r.Focused == node && !showingPlaceholder && int(r.now.UnixMilli()/530)%2 == 0 {
		runes := []rune(value)
		caret := max(0, min(len(runes), r.Selection.Caret))
		prefix := string(runes[:caret])
		face := r.Fonts.face(node, r.fontSize(node))
		advance := float32(text.Advance(prefix, face)) + float32(caret)*r.letterSpacingValue(node)
		x := node.Box.ContentX + advance
		y := node.Box.ContentY + (node.Box.ContentH-r.fontSize(node)*1.2)/2
		vector.FillRect(screen, x, y, 1.5, r.fontSize(node)*1.2, node.Style.Accent, true)
	}
}

func (r *Renderer) paintSelect(screen *ebiten.Image, node *Node) {
	value, _ := nodeDisplayText(node)
	r.paintText(screen, node, value, true)
	x := node.Box.X + node.Box.W - node.Box.Padding.Right - 13
	y := node.Box.Y + node.Box.H/2
	vector.StrokeLine(screen, x-4, y-2, x, y+2, 1.5, node.Style.Color, true)
	vector.StrokeLine(screen, x, y+2, x+4, y-2, 1.5, node.Style.Color, true)
}

func (r *Renderer) paintProgress(screen *ebiten.Image, node *Node) {
	value, _ := strconvFloat(node.Attr("value"))
	maximum, ok := strconvFloat(node.Attr("max"))
	if !ok || maximum <= 0 {
		maximum = 1
	}
	ratio := float32(max(0, min(1, value/maximum)))
	radius := node.Box.H / 2
	track := node.Style.Background
	if track.A == 0 {
		track = color.NRGBA{R: 24, G: 39, B: 50, A: 220}
	}
	fillRoundedRect(screen, node.Box.X, node.Box.Y, node.Box.W, node.Box.H, radius, track)
	if ratio > 0 {
		fillRoundedRect(screen, node.Box.X, node.Box.Y, max(node.Box.H, node.Box.W*ratio), node.Box.H, radius, node.Style.Accent)
	}
}

func (r *Renderer) paintCheckbox(screen *ebiten.Image, node *Node) {
	if !node.HasAttr("checked") {
		return
	}
	b := node.Box
	vector.StrokeLine(screen, b.X+b.W*.23, b.Y+b.H*.52, b.X+b.W*.43, b.Y+b.H*.72, 2.2, node.Style.Accent, true)
	vector.StrokeLine(screen, b.X+b.W*.43, b.Y+b.H*.72, b.X+b.W*.78, b.Y+b.H*.28, 2.2, node.Style.Accent, true)
}

func (r *Renderer) paintRange(screen *ebiten.Image, node *Node) {
	value, _ := strconvFloat(node.Attr("value"))
	minimum, _ := strconvFloat(node.Attr("min"))
	maximum, ok := strconvFloat(node.Attr("max"))
	if !ok || maximum <= minimum {
		maximum = minimum + 100
	}
	ratio := float32(max(0, min(1, (value-minimum)/(maximum-minimum))))
	y := node.Box.Y + node.Box.H/2
	vector.FillRect(screen, node.Box.X, y-2, node.Box.W, 4, color.NRGBA{R: 31, G: 53, B: 65, A: 255}, true)
	vector.FillRect(screen, node.Box.X, y-2, node.Box.W*ratio, 4, node.Style.Accent, true)
	vector.FillCircle(screen, node.Box.X+node.Box.W*ratio, y, 7, node.Style.Color, true)
}

func (r *Renderer) wrap(node *Node, value string, maxWidth float32) []string {
	if value == "" {
		return []string{""}
	}
	if node.Style.WhiteSpace == "nowrap" || maxWidth <= 0 {
		return strings.Split(value, "\n")
	}
	face := r.Fonts.face(node, r.fontSize(node))
	var result []string
	for _, paragraph := range strings.Split(value, "\n") {
		words := strings.Fields(paragraph)
		if len(words) == 0 {
			result = append(result, "")
			continue
		}
		line := words[0]
		for _, word := range words[1:] {
			candidate := line + " " + word
			width, _ := text.Measure(candidate, face, 0)
			if float32(width)+float32(utf8.RuneCountInString(candidate))*r.letterSpacingValue(node) <= maxWidth {
				line = candidate
			} else {
				result = append(result, line)
				line = word
			}
		}
		result = append(result, line)
	}
	return result
}

func (r *Renderer) letterSpacing(node *Node, value string) float64 {
	return float64(max(0, utf8.RuneCountInString(value)-1)) * float64(r.letterSpacingValue(node))
}
func (r *Renderer) letterSpacingValue(node *Node) float32 {
	value := resolveLength(node.Style.LetterSpacing, r.fontSize(node), r.ViewportW, r.fontSize(node))
	if math.IsNaN(float64(value)) {
		return 0
	}
	return value
}

func nodeDisplayText(node *Node) (string, string) {
	if node == nil {
		return "", ""
	}
	if node.Tag == "select" {
		selected := node.Attr("value")
		first := ""
		for _, option := range node.Children {
			if option.Tag != "option" {
				continue
			}
			label := descendantText(option)
			if first == "" {
				first = label
			}
			if option.Attr("value") == selected || option.HasAttr("selected") {
				return label, ""
			}
		}
		return first, ""
	}
	if node.Tag == "input" {
		return node.Attr("value"), node.Attr("placeholder")
	}
	return node.Text, ""
}

func descendantText(node *Node) string {
	var values []string
	node.Walk(func(n *Node) {
		if n.Kind == textNode {
			values = append(values, n.Text)
		}
	})
	return strings.Join(values, " ")
}
func transformText(value, transform string) string {
	switch transform {
	case "uppercase":
		return strings.ToUpper(value)
	case "lowercase":
		return strings.ToLower(value)
	case "capitalize":
		return strings.Title(value)
	default:
		return value
	}
}
func strconvFloat(value string) (float64, bool) {
	parsed, err := strconv.ParseFloat(strings.TrimSpace(value), 64)
	return parsed, err == nil
}

func withAlpha(clr color.NRGBA, opacity float32) color.NRGBA {
	clr.A = uint8(float32(clr.A) * max(float32(0), min(float32(1), opacity)))
	return clr
}

func fillRoundedRect(screen *ebiten.Image, x, y, width, height, radius float32, clr color.Color) {
	if width <= 0 || height <= 0 {
		return
	}
	radius = max(float32(0), min(radius, min(width, height)/2))
	if radius <= .5 {
		vector.FillRect(screen, x, y, width, height, clr, true)
		return
	}
	vector.FillRect(screen, x+radius, y, width-2*radius, height, clr, true)
	vector.FillRect(screen, x, y+radius, width, height-2*radius, clr, true)
	vector.FillCircle(screen, x+radius, y+radius, radius, clr, true)
	vector.FillCircle(screen, x+width-radius, y+radius, radius, clr, true)
	vector.FillCircle(screen, x+radius, y+height-radius, radius, clr, true)
	vector.FillCircle(screen, x+width-radius, y+height-radius, radius, clr, true)
}

func strokeRoundedRect(screen *ebiten.Image, x, y, width, height, radius, strokeWidth float32, clr color.Color) {
	if width <= 0 || height <= 0 || strokeWidth <= 0 {
		return
	}
	// Ebitengine's path stroker batches complex rounded paths until the image is
	// read. Hundreds of UI boxes can make a diagnostic capture unnecessarily
	// expensive, so the prototype uses the fast rectangle stroke and lets the
	// rounded surface beneath it carry the silhouette.
	_ = radius
	vector.StrokeRect(screen, x, y, width, height, strokeWidth, clr, true)
}

func fillRoundedGradient(screen *ebiten.Image, x, y, width, height, radius float32, from, to color.NRGBA, angle float32) {
	if width <= 0 || height <= 0 {
		return
	}
	radius = min(radius, min(width, height)/2)
	horizontal := math.Abs(math.Sin(float64(angle)*math.Pi/180)) < .72
	steps := int(max(float32(8), min(float32(32), choose(horizontal, width, height))))
	for i := 0; i < steps; i++ {
		t := float32(i) / float32(max(1, steps-1))
		clr := mixColor(from, to, t)
		if horizontal {
			sx := x + width*float32(i)/float32(steps)
			vector.FillRect(screen, sx, y, width/float32(steps)+1, height, clr, true)
		} else {
			sy := y + height*float32(i)/float32(steps)
			inset := roundedInset(sy-y, height, radius)
			vector.FillRect(screen, x+inset, sy, max(float32(0), width-2*inset), height/float32(steps)+1, clr, true)
		}
	}
}

func roundedInset(localY, height, radius float32) float32 {
	edge := min(localY, height-localY)
	if edge >= radius || radius <= 0 {
		return 0
	}
	dy := radius - edge
	return radius - float32(math.Sqrt(float64(max(float32(0), radius*radius-dy*dy))))
}
func mixColor(a, b color.NRGBA, t float32) color.NRGBA {
	mix := func(x, y uint8) uint8 { return uint8(float32(x) + (float32(y)-float32(x))*t) }
	return color.NRGBA{mix(a.R, b.R), mix(a.G, b.G), mix(a.B, b.B), mix(a.A, b.A)}
}
func rectangle(x, y, w, h float32) image.Rectangle {
	return image.Rect(int(math.Floor(float64(x))), int(math.Floor(float64(y))), int(math.Ceil(float64(x+w))), int(math.Ceil(float64(y+h))))
}
func offsetTree(node *Node, x, y float32) {
	node.Box.X += x
	node.Box.Y += y
	node.Box.ContentX += x
	node.Box.ContentY += y
	for _, child := range node.Children {
		offsetTree(child, x, y)
	}
}
func choose[T any](condition bool, yes, no T) T {
	if condition {
		return yes
	}
	return no
}
