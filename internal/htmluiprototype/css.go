package htmluiprototype

import (
	"fmt"
	"image/color"
	"io"
	"math"
	"strconv"
	"strings"
	"unicode"

	parse "github.com/tdewolff/parse/v2"
	cssparser "github.com/tdewolff/parse/v2/css"
)

type displayMode uint8

const (
	displayBlock displayMode = iota
	displayFlex
	displayGrid
	displayNone
)

type positionMode uint8

const (
	positionRelative positionMode = iota
	positionAbsolute
	positionFixed
)

type flexDirection uint8

const (
	directionRow flexDirection = iota
	directionColumn
)

type wrapMode uint8

const (
	noWrap wrapMode = iota
	wrap
)

type alignment uint8

const (
	alignStart alignment = iota
	alignCenter
	alignEnd
	alignStretch
	alignSpaceBetween
	alignSpaceAround
	alignSpaceEvenly
)

type overflowMode uint8

const (
	overflowVisible overflowMode = iota
	overflowHidden
	overflowAuto
)

type lengthUnit uint8

const (
	unitAuto lengthUnit = iota
	unitPX
	unitPercent
	unitVW
	unitVH
	unitREM
	unitEM
	unitFR
)

type Length struct {
	Value float32
	Unit  lengthUnit
}

func px(value float32) Length { return Length{Value: value, Unit: unitPX} }
func autoLength() Length      { return Length{Unit: unitAuto} }

type Edges struct {
	Top, Right, Bottom, Left Length
}

type Border struct {
	Width Length
	Color color.NRGBA
}

type Shadow struct {
	X, Y, Blur, Spread float32
	Color              color.NRGBA
}

type Gradient struct {
	Enabled bool
	Angle   float32
	From    color.NRGBA
	To      color.NRGBA
}

type GridTrack struct {
	Length Length
}

// Style is the computed CSS subset. It deliberately concentrates on the parts
// that are useful for game UI: box model, responsive layout, type, surfaces,
// state styling, and overlays.
type Style struct {
	Display       displayMode
	Position      positionMode
	FlexDirection flexDirection
	FlexWrap      wrapMode
	Justify       alignment
	AlignItems    alignment
	AlignSelf     alignment
	OverflowX     overflowMode
	OverflowY     overflowMode

	Width, Height, MinWidth, MinHeight, MaxWidth, MaxHeight Length
	Top, Right, Bottom, Left                                Length
	Margin, Padding                                         Edges
	Gap, RowGap, ColumnGap                                  Length
	FlexGrow, FlexShrink                                    float32
	FlexBasis                                               Length
	AspectRatio                                             float32

	GridColumns, GridRows           []GridTrack
	GridColumnStart, GridColumnSpan int
	GridRowStart, GridRowSpan       int
	GridAutoFlow                    string

	Background   color.NRGBA
	Gradient     Gradient
	Color        color.NRGBA
	Accent       color.NRGBA
	Border       Border
	BorderLeft   Border
	BorderRadius Length
	Shadow       Shadow
	Opacity      float32

	FontSize      Length
	FontWeight    int
	FontFamily    string
	LineHeight    float32
	LetterSpacing Length
	TextAlign     alignment
	TextTransform string
	WhiteSpace    string
	Cursor        string
	PointerEvents bool
	Visibility    bool
	ZIndex        int
	Vars          map[string]string
}

func defaultStyle(n *Node, parent *Style) Style {
	s := Style{
		Display:         displayBlock,
		Position:        positionRelative,
		FlexDirection:   directionRow,
		FlexWrap:        noWrap,
		Justify:         alignStart,
		AlignItems:      alignStretch,
		AlignSelf:       alignStretch,
		OverflowX:       overflowVisible,
		OverflowY:       overflowVisible,
		Width:           autoLength(),
		Height:          autoLength(),
		MinWidth:        autoLength(),
		MinHeight:       autoLength(),
		MaxWidth:        autoLength(),
		MaxHeight:       autoLength(),
		Top:             autoLength(),
		Right:           autoLength(),
		Bottom:          autoLength(),
		Left:            autoLength(),
		Gap:             px(0),
		RowGap:          autoLength(),
		ColumnGap:       autoLength(),
		FlexShrink:      1,
		FlexBasis:       autoLength(),
		GridColumnStart: -1,
		GridRowStart:    -1,
		GridColumnSpan:  1,
		GridRowSpan:     1,
		Background:      color.NRGBA{},
		Color:           color.NRGBA{R: 224, G: 235, B: 240, A: 255},
		Accent:          color.NRGBA{R: 87, G: 226, B: 218, A: 255},
		Border:          Border{Width: px(0)},
		BorderLeft:      Border{Width: px(0)},
		BorderRadius:    px(0),
		Opacity:         1,
		FontSize:        px(16),
		FontWeight:      400,
		FontFamily:      "sans",
		LineHeight:      1.25,
		LetterSpacing:   px(0),
		TextAlign:       alignStart,
		WhiteSpace:      "normal",
		Cursor:          "default",
		PointerEvents:   true,
		Visibility:      true,
		Vars:            map[string]string{},
	}
	if parent != nil {
		s.Color = parent.Color
		s.Accent = parent.Accent
		s.FontSize = parent.FontSize
		s.FontWeight = parent.FontWeight
		s.FontFamily = parent.FontFamily
		s.LineHeight = parent.LineHeight
		s.LetterSpacing = parent.LetterSpacing
		s.TextAlign = parent.TextAlign
		s.TextTransform = parent.TextTransform
		s.WhiteSpace = parent.WhiteSpace
		for key, value := range parent.Vars {
			s.Vars[key] = value
		}
	}
	if n != nil {
		switch n.Tag {
		case "body":
			s.Width, s.Height = Length{100, unitPercent}, Length{100, unitPercent}
			s.OverflowX, s.OverflowY = overflowHidden, overflowHidden
		case "button":
			s.Display, s.AlignItems, s.Justify = displayFlex, alignCenter, alignCenter
			s.Cursor = "pointer"
		case "input":
			if n.Attr("type") == "checkbox" || n.Attr("type") == "range" {
				s.Cursor = "pointer"
			} else {
				s.Cursor = "text"
			}
		case "select":
			s.Cursor = "pointer"
		case "progress", "meter":
			s.Height = px(8)
		case "option":
			s.Display = displayNone
		case "strong", "b":
			s.FontWeight = 700
		}
	}
	return s
}

type declaration struct {
	Property  string
	Value     string
	Important bool
}

type Rule struct {
	Selectors []Selector
	Decls     []declaration
	Media     string
	Order     int
}

type Stylesheet struct {
	Rules    []Rule
	Warnings []string
}

func ParseCSS(r io.Reader) (*Stylesheet, error) {
	p := cssparser.NewParser(parse.NewInput(r), false)
	result := &Stylesheet{}
	var current *Rule
	media := []string{}
	order := 0
	for {
		grammar, _, data := p.Next()
		if grammar == cssparser.ErrorGrammar {
			if err := p.Err(); err != nil && err != io.EOF {
				return nil, fmt.Errorf("parse CSS: %w", err)
			}
			break
		}
		switch grammar {
		case cssparser.BeginAtRuleGrammar:
			name := strings.TrimPrefix(strings.ToLower(strings.TrimSpace(string(data))), "@")
			if name == "media" {
				media = append(media, tokensText(p.Values()))
			} else {
				media = append(media, "unsupported:"+name)
			}
		case cssparser.EndAtRuleGrammar:
			if len(media) > 0 {
				media = media[:len(media)-1]
			}
		case cssparser.BeginRulesetGrammar:
			raw := strings.TrimSpace(string(data) + tokensText(p.Values()))
			selectors, err := parseSelectorList(raw)
			if err != nil {
				result.Warnings = append(result.Warnings, err.Error())
				current = nil
				continue
			}
			current = &Rule{Selectors: selectors, Order: order}
			if len(media) > 0 {
				current.Media = strings.Join(media, " and ")
			}
			order++
		case cssparser.DeclarationGrammar, cssparser.CustomPropertyGrammar:
			if current == nil {
				continue
			}
			value := strings.TrimSpace(tokensText(p.Values()))
			important := false
			if index := strings.LastIndex(strings.ToLower(value), "!important"); index >= 0 && strings.TrimSpace(value[index:]) == "!important" {
				value, important = strings.TrimSpace(value[:index]), true
			}
			current.Decls = append(current.Decls, declaration{Property: strings.ToLower(strings.TrimSpace(string(data))), Value: value, Important: important})
		case cssparser.EndRulesetGrammar:
			if current != nil {
				result.Rules = append(result.Rules, *current)
			}
			current = nil
		}
	}
	return result, nil
}

func tokensText(tokens []cssparser.Token) string {
	var out strings.Builder
	for _, token := range tokens {
		out.Write(token.Data)
	}
	return out.String()
}

type combinator uint8

const (
	descendant combinator = iota
	child
)

type selectorPart struct {
	Tag        string
	ID         string
	Classes    []string
	Attributes map[string]*string
	Pseudos    []string
	ToPrevious combinator
}

type Selector struct {
	Parts       []selectorPart
	Specificity int
	Raw         string
}

func parseSelectorList(raw string) ([]Selector, error) {
	groups := splitCSSList(raw)
	selectors := make([]Selector, 0, len(groups))
	for _, group := range groups {
		selector, err := parseSelector(strings.TrimSpace(group))
		if err != nil {
			return nil, err
		}
		selectors = append(selectors, selector)
	}
	return selectors, nil
}

func parseSelector(raw string) (Selector, error) {
	result := Selector{Raw: raw}
	if raw == "" {
		return result, fmt.Errorf("empty CSS selector")
	}
	segments, relations := splitSelector(raw)
	for i, segment := range segments {
		part, specificity, err := parseSelectorPart(segment)
		if err != nil {
			return result, fmt.Errorf("selector %q: %w", raw, err)
		}
		if i > 0 {
			part.ToPrevious = relations[i-1]
		}
		result.Parts = append(result.Parts, part)
		result.Specificity += specificity
	}
	return result, nil
}

func splitSelector(raw string) ([]string, []combinator) {
	var segments []string
	var relations []combinator
	var current strings.Builder
	depth := 0
	pending, hasPending := descendant, false
	flush := func() {
		value := strings.TrimSpace(current.String())
		if value == "" {
			return
		}
		if len(segments) > 0 {
			relation := descendant
			if hasPending {
				relation = pending
			}
			relations = append(relations, relation)
		}
		segments = append(segments, value)
		current.Reset()
		hasPending = false
	}
	for _, r := range raw {
		switch {
		case r == '[' || r == '(':
			depth++
			current.WriteRune(r)
		case r == ']' || r == ')':
			depth--
			current.WriteRune(r)
		case depth == 0 && r == '>':
			flush()
			pending, hasPending = child, true
		case depth == 0 && unicode.IsSpace(r):
			flush()
			if !hasPending {
				pending, hasPending = descendant, true
			}
		default:
			current.WriteRune(r)
		}
	}
	flush()
	return segments, relations
}

func parseSelectorPart(raw string) (selectorPart, int, error) {
	part := selectorPart{Attributes: map[string]*string{}}
	specificity := 0
	for i := 0; i < len(raw); {
		switch raw[i] {
		case '#':
			value, next := selectorIdentifier(raw, i+1)
			part.ID, i, specificity = value, next, specificity+100
		case '.':
			value, next := selectorIdentifier(raw, i+1)
			part.Classes, i, specificity = append(part.Classes, value), next, specificity+10
		case ':':
			value, next := selectorIdentifier(raw, i+1)
			if next < len(raw) && raw[next] == '(' {
				end := matchingBracket(raw, next, '(', ')')
				if end < 0 {
					return part, 0, fmt.Errorf("unterminated pseudo-class")
				}
				value += raw[next : end+1]
				next = end + 1
			}
			part.Pseudos, i, specificity = append(part.Pseudos, strings.ToLower(value)), next, specificity+10
		case '[':
			end := matchingBracket(raw, i, '[', ']')
			if end < 0 {
				return part, 0, fmt.Errorf("unterminated attribute selector")
			}
			content := strings.TrimSpace(raw[i+1 : end])
			name, value, found := strings.Cut(content, "=")
			name = strings.ToLower(strings.TrimSpace(name))
			if found {
				cleaned := strings.Trim(strings.TrimSpace(value), "\"'")
				part.Attributes[name] = &cleaned
			} else {
				part.Attributes[name] = nil
			}
			i, specificity = end+1, specificity+10
		default:
			value, next := selectorIdentifier(raw, i)
			if value == "" && raw[i] == '*' {
				value, next = "*", i+1
			}
			if value == "" {
				return part, 0, fmt.Errorf("unsupported token near %q", raw[i:])
			}
			part.Tag, i = strings.ToLower(value), next
			if value != "*" {
				specificity++
			}
		}
	}
	return part, specificity, nil
}

func selectorIdentifier(value string, start int) (string, int) {
	i := start
	for i < len(value) {
		r := rune(value[i])
		if !(unicode.IsLetter(r) || unicode.IsDigit(r) || r == '-' || r == '_') {
			break
		}
		i++
	}
	return value[start:i], i
}

func matchingBracket(value string, start int, open, close byte) int {
	depth := 0
	for i := start; i < len(value); i++ {
		switch value[i] {
		case open:
			depth++
		case close:
			depth--
			if depth == 0 {
				return i
			}
		}
	}
	return -1
}

type PseudoState struct {
	Hovered *Node
	Active  *Node
	Focused *Node
}

func (s Selector) Matches(node *Node, state PseudoState) bool {
	if len(s.Parts) == 0 || !matchSelectorPart(s.Parts[len(s.Parts)-1], node, state) {
		return false
	}
	current := node
	for i := len(s.Parts) - 1; i > 0; i-- {
		relation := s.Parts[i].ToPrevious
		previous := s.Parts[i-1]
		if relation == child {
			current = current.Parent
			if current == nil || !matchSelectorPart(previous, current, state) {
				return false
			}
			continue
		}
		matched := false
		for current = current.Parent; current != nil; current = current.Parent {
			if matchSelectorPart(previous, current, state) {
				matched = true
				break
			}
		}
		if !matched {
			return false
		}
	}
	return true
}

func matchSelectorPart(part selectorPart, node *Node, state PseudoState) bool {
	if node == nil || (part.Tag != "" && part.Tag != "*" && part.Tag != node.Tag) || (part.ID != "" && part.ID != node.ID) {
		return false
	}
	for _, class := range part.Classes {
		if !node.HasClass(class) {
			return false
		}
	}
	for name, expected := range part.Attributes {
		actual, ok := node.Attrs[name]
		if !ok || (expected != nil && actual != *expected) {
			return false
		}
	}
	for _, pseudo := range part.Pseudos {
		switch {
		case pseudo == "root":
			if node.Parent != nil {
				return false
			}
		case pseudo == "hover":
			if !isNodeOrAncestor(node, state.Hovered) {
				return false
			}
		case pseudo == "active":
			if !isNodeOrAncestor(node, state.Active) {
				return false
			}
		case pseudo == "focus":
			if state.Focused != node {
				return false
			}
		case pseudo == "disabled":
			if !node.HasAttr("disabled") {
				return false
			}
		case pseudo == "checked":
			if !node.HasAttr("checked") {
				return false
			}
		case pseudo == "first-child":
			if elementIndex(node) != 1 {
				return false
			}
		case pseudo == "last-child":
			if node.Parent == nil || elementIndex(node) != elementChildCount(node.Parent) {
				return false
			}
		case strings.HasPrefix(pseudo, "nth-child("):
			value := strings.TrimSuffix(strings.TrimPrefix(pseudo, "nth-child("), ")")
			index, _ := strconv.Atoi(strings.TrimSpace(value))
			if elementIndex(node) != index {
				return false
			}
		default:
			return false
		}
	}
	return true
}

func isNodeOrAncestor(candidate, node *Node) bool {
	for current := node; current != nil; current = current.Parent {
		if current == candidate {
			return true
		}
	}
	return false
}

func elementIndex(node *Node) int {
	if node == nil || node.Parent == nil {
		return 1
	}
	index := 0
	for _, sibling := range node.Parent.Children {
		if sibling.Kind == elementNode {
			index++
		}
		if sibling == node {
			return index
		}
	}
	return 0
}

func elementChildCount(node *Node) int {
	count := 0
	for _, child := range node.Children {
		if child.Kind == elementNode {
			count++
		}
	}
	return count
}

type cascadeValue struct {
	Value       string
	Important   bool
	Specificity int
	Order       int
}

func (sheet *Stylesheet) Apply(doc *Document, viewport Box, state PseudoState) {
	var apply func(*Node, *Style)
	apply = func(node *Node, parent *Style) {
		style := defaultStyle(node, parent)
		winners := map[string]cascadeValue{}
		for _, rule := range sheet.Rules {
			if !mediaMatches(rule.Media, viewport.W, viewport.H) {
				continue
			}
			for _, selector := range rule.Selectors {
				if !selector.Matches(node, state) {
					continue
				}
				for _, decl := range rule.Decls {
					candidate := cascadeValue{decl.Value, decl.Important, selector.Specificity, rule.Order}
					current, exists := winners[decl.Property]
					if !exists || cascadeWins(candidate, current) {
						winners[decl.Property] = candidate
					}
				}
			}
		}
		if inline := node.Attr("style"); inline != "" {
			for _, decl := range parseInlineDeclarations(inline) {
				winners[decl.Property] = cascadeValue{decl.Value, decl.Important, 1000, math.MaxInt}
			}
		}
		for property, winner := range winners {
			if strings.HasPrefix(property, "--") {
				style.Vars[property] = winner.Value
			}
		}
		for property, winner := range winners {
			if strings.HasPrefix(property, "--") {
				continue
			}
			applyProperty(&style, property, resolveVariables(winner.Value, style.Vars))
		}
		node.Style = style
		// Descendants of display:none cannot contribute layout, paint, or input.
		// Deferring their cascade until the ancestor is shown keeps hover/focus
		// reflows proportional to the active screen instead of every authored
		// variant retained in the document.
		if style.Display == displayNone {
			return
		}
		for _, child := range node.Children {
			apply(child, &node.Style)
		}
	}
	apply(doc.Root, nil)
}

func cascadeWins(candidate, current cascadeValue) bool {
	if candidate.Important != current.Important {
		return candidate.Important
	}
	return candidate.Specificity > current.Specificity || (candidate.Specificity == current.Specificity && candidate.Order >= current.Order)
}

func parseInlineDeclarations(value string) []declaration {
	p := cssparser.NewParser(parse.NewInput(strings.NewReader(value)), true)
	var result []declaration
	for {
		grammar, _, data := p.Next()
		if grammar == cssparser.ErrorGrammar {
			break
		}
		if grammar == cssparser.DeclarationGrammar {
			result = append(result, declaration{Property: strings.ToLower(string(data)), Value: strings.TrimSpace(tokensText(p.Values()))})
		}
	}
	return result
}

func resolveVariables(value string, vars map[string]string) string {
	for attempts := 0; attempts < 12; attempts++ {
		start := strings.Index(value, "var(")
		if start < 0 {
			return value
		}
		end := matchingBracket(value, start+3, '(', ')')
		if end < 0 {
			return value
		}
		body := value[start+4 : end]
		name, fallback, _ := strings.Cut(body, ",")
		replacement, ok := vars[strings.TrimSpace(name)]
		if !ok {
			replacement = strings.TrimSpace(fallback)
		}
		value = value[:start] + replacement + value[end+1:]
	}
	return value
}

func applyProperty(s *Style, property, value string) {
	value = strings.TrimSpace(value)
	switch property {
	case "display":
		switch value {
		case "flex", "inline-flex":
			s.Display = displayFlex
		case "grid", "inline-grid":
			s.Display = displayGrid
		case "none":
			s.Display = displayNone
		default:
			s.Display = displayBlock
		}
	case "position":
		switch value {
		case "absolute":
			s.Position = positionAbsolute
		case "fixed":
			s.Position = positionFixed
		default:
			s.Position = positionRelative
		}
	case "flex-direction":
		if strings.Contains(value, "column") {
			s.FlexDirection = directionColumn
		} else {
			s.FlexDirection = directionRow
		}
	case "flex-wrap":
		if value == "wrap" {
			s.FlexWrap = wrap
		} else {
			s.FlexWrap = noWrap
		}
	case "justify-content":
		s.Justify = parseAlignment(value)
	case "align-items":
		s.AlignItems = parseAlignment(value)
	case "align-self":
		s.AlignSelf = parseAlignment(value)
	case "overflow":
		s.OverflowX, s.OverflowY = parseOverflow(value), parseOverflow(value)
	case "overflow-x":
		s.OverflowX = parseOverflow(value)
	case "overflow-y":
		s.OverflowY = parseOverflow(value)
	case "width":
		s.Width = parseLength(value)
	case "height":
		s.Height = parseLength(value)
	case "min-width":
		s.MinWidth = parseLength(value)
	case "min-height":
		s.MinHeight = parseLength(value)
	case "max-width":
		s.MaxWidth = parseLength(value)
	case "max-height":
		s.MaxHeight = parseLength(value)
	case "top":
		s.Top = parseLength(value)
	case "right":
		s.Right = parseLength(value)
	case "bottom":
		s.Bottom = parseLength(value)
	case "left":
		s.Left = parseLength(value)
	case "inset":
		assignEdges(&s.Top, &s.Right, &s.Bottom, &s.Left, value)
	case "margin":
		assignEdges(&s.Margin.Top, &s.Margin.Right, &s.Margin.Bottom, &s.Margin.Left, value)
	case "margin-top":
		s.Margin.Top = parseLength(value)
	case "margin-right":
		s.Margin.Right = parseLength(value)
	case "margin-bottom":
		s.Margin.Bottom = parseLength(value)
	case "margin-left":
		s.Margin.Left = parseLength(value)
	case "padding":
		assignEdges(&s.Padding.Top, &s.Padding.Right, &s.Padding.Bottom, &s.Padding.Left, value)
	case "padding-top":
		s.Padding.Top = parseLength(value)
	case "padding-right":
		s.Padding.Right = parseLength(value)
	case "padding-bottom":
		s.Padding.Bottom = parseLength(value)
	case "padding-left":
		s.Padding.Left = parseLength(value)
	case "gap":
		values := strings.Fields(value)
		s.Gap = parseLength(values[0])
		s.RowGap, s.ColumnGap = s.Gap, s.Gap
		if len(values) > 1 {
			s.ColumnGap = parseLength(values[1])
		}
	case "row-gap":
		s.RowGap = parseLength(value)
	case "column-gap":
		s.ColumnGap = parseLength(value)
	case "flex-grow":
		parsed, _ := strconv.ParseFloat(value, 32)
		s.FlexGrow = float32(parsed)
	case "flex-shrink":
		parsed, _ := strconv.ParseFloat(value, 32)
		s.FlexShrink = float32(parsed)
	case "flex-basis":
		s.FlexBasis = parseLength(value)
	case "flex":
		parts := strings.Fields(value)
		if len(parts) > 0 {
			parsed, _ := strconv.ParseFloat(parts[0], 32)
			s.FlexGrow = float32(parsed)
		}
		if len(parts) > 1 {
			parsed, _ := strconv.ParseFloat(parts[1], 32)
			s.FlexShrink = float32(parsed)
		}
		if len(parts) > 2 {
			s.FlexBasis = parseLength(parts[2])
		}
	case "aspect-ratio":
		parts := strings.FieldsFunc(value, func(r rune) bool { return r == '/' || unicode.IsSpace(r) })
		if len(parts) > 0 {
			a, _ := strconv.ParseFloat(parts[0], 32)
			s.AspectRatio = float32(a)
		}
		if len(parts) > 1 {
			b, _ := strconv.ParseFloat(parts[1], 32)
			if b != 0 {
				s.AspectRatio /= float32(b)
			}
		}
	case "grid-template-columns":
		s.GridColumns = parseGridTracks(value)
	case "grid-template-rows":
		s.GridRows = parseGridTracks(value)
	case "grid-column":
		s.GridColumnStart, s.GridColumnSpan = parseGridPlacement(value)
	case "grid-row":
		s.GridRowStart, s.GridRowSpan = parseGridPlacement(value)
	case "grid-auto-flow":
		s.GridAutoFlow = value
	case "background", "background-color":
		if gradient, ok := parseGradient(value); ok {
			s.Gradient = gradient
		} else if parsed, ok := parseColor(value); ok {
			s.Background = parsed
		}
	case "color":
		if parsed, ok := parseColor(value); ok {
			s.Color = parsed
		}
	case "accent-color":
		if parsed, ok := parseColor(value); ok {
			s.Accent = parsed
		}
	case "opacity":
		parsed, _ := strconv.ParseFloat(value, 32)
		s.Opacity = float32(parsed)
	case "border":
		s.Border = parseBorder(value)
	case "border-width":
		s.Border.Width = parseLength(value)
	case "border-color":
		if parsed, ok := parseColor(value); ok {
			s.Border.Color = parsed
		}
	case "border-left":
		s.BorderLeft = parseBorder(value)
	case "border-left-width":
		s.BorderLeft.Width = parseLength(value)
	case "border-left-color":
		if parsed, ok := parseColor(value); ok {
			s.BorderLeft.Color = parsed
		}
	case "border-radius":
		s.BorderRadius = parseLength(strings.Fields(value)[0])
	case "box-shadow":
		s.Shadow = parseShadow(value)
	case "font-size":
		s.FontSize = parseLength(value)
	case "font-weight":
		if value == "bold" {
			s.FontWeight = 700
		} else {
			s.FontWeight, _ = strconv.Atoi(value)
		}
	case "font-family":
		s.FontFamily = strings.Trim(strings.TrimSpace(strings.Split(value, ",")[0]), "\"'")
	case "line-height":
		trimmed := strings.TrimSuffix(value, "px")
		parsed, _ := strconv.ParseFloat(trimmed, 32)
		s.LineHeight = float32(parsed)
		if strings.HasSuffix(value, "px") && resolveLength(s.FontSize, 0, 0, 16) > 0 {
			s.LineHeight /= resolveLength(s.FontSize, 0, 0, 16)
		}
	case "letter-spacing":
		s.LetterSpacing = parseLength(value)
	case "text-align":
		s.TextAlign = parseAlignment(value)
	case "text-transform":
		s.TextTransform = value
	case "white-space":
		s.WhiteSpace = value
	case "cursor":
		s.Cursor = value
	case "pointer-events":
		s.PointerEvents = value != "none"
	case "visibility":
		s.Visibility = value != "hidden"
	case "z-index":
		s.ZIndex, _ = strconv.Atoi(value)
	}
}

func parseAlignment(value string) alignment {
	switch value {
	case "center":
		return alignCenter
	case "end", "flex-end", "right":
		return alignEnd
	case "stretch":
		return alignStretch
	case "space-between":
		return alignSpaceBetween
	case "space-around":
		return alignSpaceAround
	case "space-evenly":
		return alignSpaceEvenly
	default:
		return alignStart
	}
}

func parseOverflow(value string) overflowMode {
	switch value {
	case "hidden", "clip":
		return overflowHidden
	case "auto", "scroll":
		return overflowAuto
	default:
		return overflowVisible
	}
}

func parseLength(value string) Length {
	value = strings.TrimSpace(strings.ToLower(value))
	if value == "" || value == "auto" || value == "normal" {
		return autoLength()
	}
	units := []struct {
		suffix string
		unit   lengthUnit
	}{{"rem", unitREM}, {"px", unitPX}, {"%", unitPercent}, {"vw", unitVW}, {"vh", unitVH}, {"em", unitEM}, {"fr", unitFR}}
	for _, candidate := range units {
		if strings.HasSuffix(value, candidate.suffix) {
			parsed, _ := strconv.ParseFloat(strings.TrimSpace(strings.TrimSuffix(value, candidate.suffix)), 32)
			return Length{float32(parsed), candidate.unit}
		}
	}
	parsed, _ := strconv.ParseFloat(value, 32)
	return px(float32(parsed))
}

func resolveLength(value Length, parent, viewport, fontSize float32) float32 {
	switch value.Unit {
	case unitPX:
		return value.Value
	case unitPercent:
		return parent * value.Value / 100
	case unitVW, unitVH:
		return viewport * value.Value / 100
	case unitREM:
		return 16 * value.Value
	case unitEM:
		return fontSize * value.Value
	default:
		return float32(math.NaN())
	}
}

func assignEdges(top, right, bottom, left *Length, value string) {
	parts := strings.Fields(value)
	if len(parts) == 0 {
		return
	}
	values := make([]Length, len(parts))
	for i := range parts {
		values[i] = parseLength(parts[i])
	}
	switch len(values) {
	case 1:
		*top, *right, *bottom, *left = values[0], values[0], values[0], values[0]
	case 2:
		*top, *bottom, *right, *left = values[0], values[0], values[1], values[1]
	case 3:
		*top, *right, *left, *bottom = values[0], values[1], values[1], values[2]
	default:
		*top, *right, *bottom, *left = values[0], values[1], values[2], values[3]
	}
}

func parseBorder(value string) Border {
	result := Border{Width: px(0)}
	for _, part := range strings.Fields(value) {
		if parsed, ok := parseColor(part); ok {
			result.Color = parsed
			continue
		}
		if part == "solid" || part == "none" {
			continue
		}
		result.Width = parseLength(part)
	}
	return result
}

func parseShadow(value string) Shadow {
	if value == "none" {
		return Shadow{}
	}
	parts := strings.Fields(value)
	var numbers []float32
	result := Shadow{Color: color.NRGBA{A: 100}}
	for _, part := range parts {
		if parsed, ok := parseColor(part); ok {
			result.Color = parsed
			continue
		}
		length := parseLength(part)
		if length.Unit == unitPX {
			numbers = append(numbers, length.Value)
		}
	}
	if len(numbers) > 0 {
		result.X = numbers[0]
	}
	if len(numbers) > 1 {
		result.Y = numbers[1]
	}
	if len(numbers) > 2 {
		result.Blur = numbers[2]
	}
	if len(numbers) > 3 {
		result.Spread = numbers[3]
	}
	return result
}

func parseGradient(value string) (Gradient, bool) {
	value = strings.TrimSpace(value)
	if !strings.HasPrefix(value, "linear-gradient(") || !strings.HasSuffix(value, ")") {
		return Gradient{}, false
	}
	parts := splitCSSList(value[len("linear-gradient(") : len(value)-1])
	result := Gradient{Enabled: true, Angle: 180}
	if len(parts) > 0 && strings.HasSuffix(strings.TrimSpace(parts[0]), "deg") {
		angle, _ := strconv.ParseFloat(strings.TrimSuffix(strings.TrimSpace(parts[0]), "deg"), 32)
		result.Angle = float32(angle)
		parts = parts[1:]
	}
	if len(parts) < 2 {
		return Gradient{}, false
	}
	from, okFrom := parseColor(strings.Fields(strings.TrimSpace(parts[0]))[0])
	to, okTo := parseColor(strings.Fields(strings.TrimSpace(parts[len(parts)-1]))[0])
	if !okFrom || !okTo {
		return Gradient{}, false
	}
	result.From, result.To = from, to
	return result, true
}

func parseColor(value string) (color.NRGBA, bool) {
	value = strings.ToLower(strings.TrimSpace(value))
	named := map[string]color.NRGBA{
		"transparent": {}, "black": {A: 255}, "white": {R: 255, G: 255, B: 255, A: 255},
		"red": {R: 255, A: 255}, "cyan": {G: 255, B: 255, A: 255},
	}
	if result, ok := named[value]; ok {
		return result, true
	}
	if strings.HasPrefix(value, "#") {
		hex := strings.TrimPrefix(value, "#")
		if len(hex) == 3 || len(hex) == 4 {
			expanded := ""
			for _, r := range hex {
				expanded += string(r) + string(r)
			}
			hex = expanded
		}
		if len(hex) == 6 {
			hex += "ff"
		}
		if len(hex) != 8 {
			return color.NRGBA{}, false
		}
		parsed, err := strconv.ParseUint(hex, 16, 32)
		if err != nil {
			return color.NRGBA{}, false
		}
		return color.NRGBA{R: uint8(parsed >> 24), G: uint8(parsed >> 16), B: uint8(parsed >> 8), A: uint8(parsed)}, true
	}
	for _, name := range []string{"rgb", "rgba"} {
		prefix := name + "("
		if strings.HasPrefix(value, prefix) && strings.HasSuffix(value, ")") {
			parts := splitCSSList(value[len(prefix) : len(value)-1])
			if len(parts) < 3 {
				return color.NRGBA{}, false
			}
			channels := [4]uint8{0, 0, 0, 255}
			for i := 0; i < 3; i++ {
				parsed, _ := strconv.ParseFloat(strings.TrimSpace(parts[i]), 64)
				channels[i] = uint8(max(0, min(255, parsed)))
			}
			if len(parts) > 3 {
				alpha, _ := strconv.ParseFloat(strings.TrimSpace(parts[3]), 64)
				channels[3] = uint8(max(0, min(255, alpha*255)))
			}
			return color.NRGBA{R: channels[0], G: channels[1], B: channels[2], A: channels[3]}, true
		}
	}
	return color.NRGBA{}, false
}

func parseGridTracks(value string) []GridTrack {
	value = strings.TrimSpace(value)
	if strings.HasPrefix(value, "repeat(") && strings.HasSuffix(value, ")") {
		body := value[len("repeat(") : len(value)-1]
		parts := splitCSSList(body)
		if len(parts) == 2 {
			count, _ := strconv.Atoi(strings.TrimSpace(parts[0]))
			track := GridTrack{parseLength(strings.TrimSpace(parts[1]))}
			result := make([]GridTrack, max(0, count))
			for i := range result {
				result[i] = track
			}
			return result
		}
	}
	parts := strings.Fields(value)
	result := make([]GridTrack, 0, len(parts))
	for _, part := range parts {
		result = append(result, GridTrack{parseLength(part)})
	}
	return result
}

func parseGridPlacement(value string) (start, span int) {
	parts := strings.Split(value, "/")
	if len(parts) > 0 {
		start, _ = strconv.Atoi(strings.TrimSpace(parts[0]))
		if start > 0 {
			start--
		}
	}
	span = 1
	if len(parts) > 1 {
		right := strings.TrimSpace(parts[1])
		if strings.HasPrefix(right, "span ") {
			span, _ = strconv.Atoi(strings.TrimSpace(strings.TrimPrefix(right, "span ")))
		} else if end, err := strconv.Atoi(right); err == nil {
			span = max(1, end-1-start)
		}
	}
	return
}

func mediaMatches(query string, width, height float32) bool {
	if query == "" {
		return true
	}
	if strings.Contains(query, "unsupported:") {
		return false
	}
	query = strings.ToLower(query)
	conditions := strings.Split(query, "and")
	for _, condition := range conditions {
		condition = strings.Trim(strings.TrimSpace(condition), "()")
		name, raw, ok := strings.Cut(condition, ":")
		if !ok {
			continue
		}
		value := parseLength(strings.TrimSpace(raw)).Value
		switch strings.TrimSpace(name) {
		case "max-width":
			if width > value {
				return false
			}
		case "min-width":
			if width < value {
				return false
			}
		case "max-height":
			if height > value {
				return false
			}
		case "min-height":
			if height < value {
				return false
			}
		}
	}
	return true
}

func splitCSSList(value string) []string {
	var result []string
	start, depth := 0, 0
	quote := rune(0)
	for i, r := range value {
		if quote != 0 {
			if r == quote {
				quote = 0
			}
			continue
		}
		switch r {
		case '\'', '"':
			quote = r
		case '(', '[':
			depth++
		case ')', ']':
			depth--
		case ',':
			if depth == 0 {
				result = append(result, strings.TrimSpace(value[start:i]))
				start = i + 1
			}
		}
	}
	result = append(result, strings.TrimSpace(value[start:]))
	return result
}
