package ebitenapp

import (
	"image/color"
	"math"

	"github.com/hajimehoshi/ebiten/v2"
	text "github.com/hajimehoshi/ebiten/v2/text/v2"
)

// Universal sharp text.
//
// Every in-game text draw is rendered at textSupersample times its native size
// and then downsampled with linear filtering, so text is crisp everywhere the
// player looks — panels, HUD, world labels, popups — not just the flight
// console. The debug UI is excluded: it is a development surface, not
// player-facing art.
//
// Glyphs are rasterised into a bounded cache of white sprites keyed by text +
// size, and tinted per draw via the colour scale, so the per-frame cost is a
// cache hit plus one composite instead of a fresh high-resolution raster.

const (
	textSupersample    = 4.0
	textSpriteCacheCap = 512
	// textSpriteMaxWidth bounds a single cached sprite in 4x pixels (~1024 px on
	// screen). Anything wider is off-screen anyway, so longer strings are
	// truncated at raster time instead of allocating a pathological image.
	textSpriteMaxWidth  = 4096
	textSpriteMaxHeight = 512
)

type textSpriteKey struct {
	text       string
	size       int
	weight     int
	runtimeID  uint64
	generation uint64
}

type textSpriteCache struct {
	images map[textSpriteKey]*ebiten.Image
	order  []textSpriteKey
}

var activeTextSprites textSpriteCache

func (c *textSpriteCache) get(value string, fonts *fontRuntime, scale float64) *ebiten.Image {
	return c.getWeighted(value, fonts, scale, 450)
}

func (c *textSpriteCache) getWeighted(value string, fonts *fontRuntime, scale float64, weight int) *ebiten.Image {
	size := fonts.faceSize(scale)
	key := textSpriteKey{text: value, size: size, weight: weight, runtimeID: fonts.id, generation: fonts.generation}
	if img, ok := c.images[key]; ok {
		return img
	}
	face := fonts.faceAtWeight(size*int(textSupersample), weight)
	rendered := truncateToWidth(value, face, textSpriteMaxWidth)
	width, height := text.Measure(rendered, face, 0)
	imageWidth := max(1, int(math.Ceil(width)))
	imageHeight := min(textSpriteMaxHeight, max(1, int(math.Ceil(height))))
	img := ebiten.NewImage(imageWidth, imageHeight)
	op := &text.DrawOptions{}
	op.ColorScale.ScaleWithColor(color.White)
	text.Draw(img, rendered, face, op)
	if c.images == nil {
		c.images = make(map[textSpriteKey]*ebiten.Image)
	}
	if len(c.images) >= textSpriteCacheCap {
		evict := c.order[0]
		delete(c.images, evict)
		c.order = c.order[1:]
	}
	c.images[key] = img
	c.order = append(c.order, key)
	return img
}

// truncateToWidth trims a string at the last rune that still fits the given
// pixel width, so cached sprites never grow pathologically wide.
func truncateToWidth(value string, face text.Face, max float64) string {
	runes := []rune(value)
	var width float64
	for i, r := range runes {
		w, _ := text.Measure(string(r), face, 0)
		if width+w > max && i > 0 {
			return string(runes[:i])
		}
		width += w
	}
	return value
}

// drawTextSprite composites a cached 4x sprite tinted with clr at screen
// position (x, y). The position is snapped to integer pixels so the 4x texel
// grid aligns with the destination grid; a fractional origin makes the linear
// downscale sample between texels and the text comes out soft or unevenly
// sharp depending on the string's width.
func drawTextSprite(screen *ebiten.Image, sprite *ebiten.Image, x, y float64, clr color.RGBA) {
	op := &ebiten.DrawImageOptions{Filter: ebiten.FilterLinear}
	op.ColorScale.ScaleWithColor(clr)
	op.GeoM.Scale(1/textSupersample, 1/textSupersample)
	op.GeoM.Translate(math.Round(x), math.Round(y))
	screen.DrawImage(sprite, op)
}
