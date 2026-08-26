package uiprototype

import (
	"bytes"
	_ "embed"
	"fmt"
	"math"

	text "github.com/hajimehoshi/ebiten/v2/text/v2"
)

// Inter is bundled locally so native and WASM builds use identical screen-
// optimized glyphs without a network dependency. The variable font lets the
// immediate-mode renderer expose real weight roles without maintaining a pile
// of separate font files.
//
//go:embed assets/fonts/InterVariable.ttf
var interVariableTTF []byte

type typeRole uint8

const (
	typeDisplay typeRole = iota
	typeTitle
	typeHeading
	typeBody
	typeLabel
	typeCaption
	typeMono
)

type typeStyle struct {
	Scale  float64
	Weight float32
}

type typography struct {
	Source *text.GoTextFaceSource
	Roles  map[typeRole]typeStyle
	faces  map[string]*text.GoTextFace
}

var uiTypography = mustTypography(theme)

func mustTypography(theme Theme) typography {
	source, err := text.NewGoTextFaceSource(bytesReader(interVariableTTF))
	if err != nil {
		panic(fmt.Errorf("load Inter variable font: %w", err))
	}
	return typography{
		Source: source,
		Roles: map[typeRole]typeStyle{
			typeDisplay: {Scale: theme.TypeDisplay, Weight: 600},
			typeTitle:   {Scale: theme.TypeTitle, Weight: 580},
			typeHeading: {Scale: theme.TypeHeading, Weight: 540},
			typeBody:    {Scale: theme.TypeBody, Weight: 450},
			typeLabel:   {Scale: theme.TypeLabel, Weight: 500},
			typeCaption: {Scale: theme.TypeCaption, Weight: 430},
			typeMono:    {Scale: theme.TypeCaption, Weight: 520},
		},
		faces: make(map[string]*text.GoTextFace),
	}
}

// bytesReader is kept tiny so the embedded font initialization is local and
// testable without exposing assets to the rest of the prototype.
func bytesReader(value []byte) *bytes.Reader { return bytes.NewReader(value) }

func (t *typography) face(baseSize, textScale float64, style typeStyle) *text.GoTextFace {
	// Text/v2 caches one glyph atlas per exact size. Callers include the active
	// render scale, so quantizing here lands each role on a real backing-canvas
	// pixel and avoids atlas churn while UI or monitor scaling changes.
	size := math.Max(9, math.Round(baseSize*style.Scale*textScale))
	key := fmt.Sprintf("%.0f/%d", size, int(style.Weight))
	if face := t.faces[key]; face != nil {
		return face
	}
	face := &text.GoTextFace{Source: t.Source, Size: size}
	face.SetVariation(text.MustParseTag("wght"), style.Weight)
	t.faces[key] = face
	return face
}
