package uiprototype

import (
	_ "embed"
	"fmt"
	"image/color"
	"math"
	"time"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/vector"
)

//go:embed assets/shaders/backdrop.kage
var backdropShaderSource []byte

//go:embed assets/shaders/surface.kage
var surfaceShaderSource []byte

var backdropShader = mustShader(backdropShaderSource, "UI backdrop")
var surfaceShader = mustShader(surfaceShaderSource, "UI surface")

func mustShader(source []byte, name string) *ebiten.Shader {
	shader, err := ebiten.NewShader(source)
	if err != nil {
		panic(fmt.Errorf("compile %s shader: %w", name, err))
	}
	return shader
}

// Theme is the prototype's complete visual vocabulary. Components refer to
// semantic roles instead of owning colours or geometry, so look-and-feel
// iterations remain local to this file and the shared primitives below.
type Theme struct {
	Canvas, CanvasRaised                          color.RGBA
	Surface, SurfaceRaised, SurfaceInteractive    color.RGBA
	SurfaceHover, SurfacePressed, SurfaceDisabled color.RGBA
	Border, BorderQuiet, Highlight                color.RGBA
	Text, TextMuted, TextDisabled                 color.RGBA
	Accent, AccentSoft, Warning, Danger           color.RGBA
	Selection, Shadow, Glow                       color.RGBA

	RadiusPanel, RadiusCard, RadiusControl, RadiusSmall float32
	BorderWidth, FocusWidth, IconStroke                 float32
	ShadowOffset, ShadowBlurSteps                       float32
	PaddingSmall, PaddingControl, PaddingPanel          float32
	FontBaseSize                                        float64
	TypeDisplay, TypeTitle, TypeHeading                 float64
	TypeBody, TypeLabel, TypeCaption                    float64

	Motion     MotionTheme
	Effects    EffectsTheme
	Components ComponentTheme
}

type MotionTheme struct {
	Hover, Press, Toggle, Focus time.Duration
}

type EffectsTheme struct {
	GlassTint, RimLight, GlowStrength float32
	BackdropNoise, BackdropVignette   float32
}

type ComponentTheme struct {
	ControlHeight, FieldHeight, IconButtonSize float32
	IconSize                                   float32
	SliderTrackHeight, MeterTrackHeight        float32
	CompactMeterTrackHeight                    float32
}

func quietCockpitTheme() Theme {
	return Theme{
		Canvas:             color.RGBA{R: 5, G: 12, B: 18, A: 255},
		CanvasRaised:       color.RGBA{R: 7, G: 19, B: 27, A: 255},
		Surface:            color.RGBA{R: 10, G: 25, B: 33, A: 242},
		SurfaceRaised:      color.RGBA{R: 13, G: 31, B: 40, A: 248},
		SurfaceInteractive: color.RGBA{R: 15, G: 35, B: 44, A: 246},
		SurfaceHover:       color.RGBA{R: 19, G: 47, B: 57, A: 250},
		SurfacePressed:     color.RGBA{R: 22, G: 62, B: 72, A: 252},
		SurfaceDisabled:    color.RGBA{R: 13, G: 27, B: 34, A: 235},
		Border:             color.RGBA{R: 61, G: 103, B: 116, A: 210},
		BorderQuiet:        color.RGBA{R: 28, G: 57, B: 67, A: 178},
		Highlight:          color.RGBA{R: 161, G: 228, B: 236, A: 155},
		Text:               color.RGBA{R: 226, G: 239, B: 243, A: 255},
		TextMuted:          color.RGBA{R: 137, G: 163, B: 172, A: 255},
		TextDisabled:       color.RGBA{R: 79, G: 102, B: 111, A: 255},
		Accent:             color.RGBA{R: 77, G: 211, B: 222, A: 255},
		AccentSoft:         color.RGBA{R: 15, G: 59, B: 68, A: 250},
		Warning:            color.RGBA{R: 231, G: 166, B: 77, A: 255},
		Danger:             color.RGBA{R: 235, G: 91, B: 105, A: 255},
		Selection:          color.RGBA{R: 28, G: 83, B: 96, A: 255},
		Shadow:             color.RGBA{R: 0, G: 4, B: 8, A: 145},
		Glow:               color.RGBA{R: 57, G: 215, B: 231, A: 42},
		RadiusPanel:        12,
		RadiusCard:         9,
		RadiusControl:      7,
		RadiusSmall:        4,
		BorderWidth:        1,
		FocusWidth:         1.5,
		IconStroke:         2,
		ShadowOffset:       4,
		ShadowBlurSteps:    3,
		PaddingSmall:       8,
		PaddingControl:     12,
		PaddingPanel:       16,
		FontBaseSize:       17,
		TypeDisplay:        1.35,
		TypeTitle:          1.15,
		TypeHeading:        1,
		TypeBody:           .82,
		TypeLabel:          .76,
		TypeCaption:        .72,
		Motion: MotionTheme{
			Hover: 120 * time.Millisecond, Press: 65 * time.Millisecond,
			Toggle: 160 * time.Millisecond, Focus: 140 * time.Millisecond,
		},
		Effects: EffectsTheme{
			GlassTint: .12, RimLight: .32, GlowStrength: .16,
			BackdropNoise: .018, BackdropVignette: .52,
		},
		Components: ComponentTheme{
			ControlHeight: 40, FieldHeight: 42, IconButtonSize: 42,
			IconSize: 20, SliderTrackHeight: 6, MeterTrackHeight: 10,
			CompactMeterTrackHeight: 7,
		},
	}
}

var theme = quietCockpitTheme()

type surfaceStyle struct {
	Fill       color.RGBA
	Border     color.RGBA
	Radius     float32
	Shadow     bool
	Glow       bool
	EdgeLight  bool
	BorderSize float32
}

func roundedPath(r rect, radius, scale float32) vector.Path {
	r = rect{r.x * scale, r.y * scale, r.w * scale, r.h * scale}
	radius *= scale
	radius = max(float32(0), min(radius, min(r.w, r.h)/2))
	var path vector.Path
	path.MoveTo(r.x+radius, r.y)
	path.LineTo(r.x+r.w-radius, r.y)
	path.QuadTo(r.x+r.w, r.y, r.x+r.w, r.y+radius)
	path.LineTo(r.x+r.w, r.y+r.h-radius)
	path.QuadTo(r.x+r.w, r.y+r.h, r.x+r.w-radius, r.y+r.h)
	path.LineTo(r.x+radius, r.y+r.h)
	path.QuadTo(r.x, r.y+r.h, r.x, r.y+r.h-radius)
	path.LineTo(r.x, r.y+radius)
	path.QuadTo(r.x, r.y, r.x+radius, r.y)
	path.Close()
	return path
}

func drawRoundedFill(screen *ebiten.Image, r rect, radius float32, clr color.RGBA, scale float32) {
	path := roundedPath(r, radius, scale)
	op := &vector.DrawPathOptions{AntiAlias: true}
	op.ColorScale.ScaleWithColor(clr)
	vector.FillPath(screen, &path, nil, op)
}

func drawRoundedStroke(screen *ebiten.Image, r rect, radius, width float32, clr color.RGBA, scale float32) {
	if width <= 0 || clr.A == 0 {
		return
	}
	path := roundedPath(r, radius, scale)
	op := &vector.DrawPathOptions{AntiAlias: true}
	op.ColorScale.ScaleWithColor(clr)
	vector.StrokePath(screen, &path, &vector.StrokeOptions{Width: width * scale, LineCap: vector.LineCapRound, LineJoin: vector.LineJoinRound}, op)
}

func (a *App) drawSurface(screen *ebiten.Image, r rect, style surfaceStyle) {
	scale := float32(a.renderScale)
	if style.Glow && theme.Effects.GlowStrength > 0 {
		for step := 3; step >= 1; step-- {
			expand := float32(step)
			glow := theme.Glow
			glow.A = uint8(float32(glow.A) * theme.Effects.GlowStrength / float32(step))
			drawRoundedFill(screen, rect{r.x - expand, r.y - expand, r.w + expand*2, r.h + expand*2}, style.Radius+expand, glow, scale)
		}
	}
	if style.Shadow {
		for step := int(theme.ShadowBlurSteps); step >= 1; step-- {
			expand := float32(step)
			shadow := rect{r.x - expand, r.y + theme.ShadowOffset - expand/2, r.w + 2*expand, r.h + 2*expand}
			clr := theme.Shadow
			clr.A = uint8(int(clr.A) / (step + 1))
			drawRoundedFill(screen, shadow, style.Radius+expand, clr, scale)
		}
	}
	borderWidth := style.BorderSize
	if borderWidth == 0 {
		borderWidth = theme.BorderWidth
	}
	op := &ebiten.DrawRectShaderOptions{}
	op.GeoM.Translate(float64(r.x)*a.renderScale, float64(r.y)*a.renderScale)
	op.Uniforms = map[string]any{
		"Fill":        rgbaUniform(style.Fill),
		"Border":      rgbaUniform(style.Border),
		"Highlight":   rgbaUniform(choose(style.EdgeLight, theme.Highlight, color.RGBA{})),
		"SurfaceSize": []float32{r.w * scale, r.h * scale},
		"Radius":      style.Radius * scale,
		"BorderWidth": borderWidth * scale,
		"GlassTint":   theme.Effects.GlassTint,
		"RimLight":    choose(style.EdgeLight, theme.Effects.RimLight, float32(0)),
	}
	screen.DrawRectShader(max(1, int(math.Ceil(float64(r.w)*a.renderScale))), max(1, int(math.Ceil(float64(r.h)*a.renderScale))), surfaceShader, op)
}

func rgbaUniform(value color.RGBA) []float32 {
	return []float32{float32(value.R) / 255, float32(value.G) / 255, float32(value.B) / 255, float32(value.A) / 255}
}

func (a *App) drawCanvasBackdrop(screen *ebiten.Image) {
	bounds := screen.Bounds()
	reduced := a.toggles[1]
	if a.backdropSurface == nil || a.backdropSurface.Bounds().Dx() != bounds.Dx() ||
		a.backdropSurface.Bounds().Dy() != bounds.Dy() || a.backdropReduced != reduced {
		if a.backdropSurface != nil {
			a.backdropSurface.Deallocate()
		}
		a.backdropSurface = ebiten.NewImage(bounds.Dx(), bounds.Dy())
		a.backdropReduced = reduced
		op := &ebiten.DrawRectShaderOptions{}
		op.Uniforms = map[string]any{
			"Resolution":       []float32{float32(bounds.Dx()), float32(bounds.Dy())},
			"NoiseStrength":    choose(reduced, float32(0), theme.Effects.BackdropNoise),
			"VignetteStrength": theme.Effects.BackdropVignette,
		}
		a.backdropSurface.DrawRectShader(bounds.Dx(), bounds.Dy(), backdropShader, op)
	}
	screen.DrawImage(a.backdropSurface, nil)
}

func panelSurface() surfaceStyle {
	return surfaceStyle{Fill: theme.Surface, Border: theme.BorderQuiet, Radius: theme.RadiusPanel, Shadow: true, EdgeLight: true}
}

func cardSurface() surfaceStyle {
	return surfaceStyle{Fill: theme.SurfaceRaised, Border: theme.BorderQuiet, Radius: theme.RadiusCard, Shadow: true}
}

func controlSurface(fill, border color.RGBA) surfaceStyle {
	return surfaceStyle{Fill: fill, Border: border, Radius: theme.RadiusControl}
}
