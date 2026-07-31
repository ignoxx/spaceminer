package ebitenapp

import (
	"image/color"
	"math"

	"github.com/hajimehoshi/ebiten/v2"
)

// This file holds visual-only ship effects: engine throttle envelope, idle
// hover bob, and the engine exhaust (flame + fading ember puffs). None of it
// touches authoritative game state; positions recorded here are presentation
// copies used for drawing.

// engineAnchor maps each spritesheet frame to the engine nozzle position,
// measured offline from the starter ship art: the ship's rear axis for that
// frame (-facing), marched from the frame center to the silhouette edge plus
// a tiny margin. Values are frame-local pixels (256x256 frame) relative to
// the frame center, already in the screen orientation of that frame, so no
// runtime rotation is needed — scale by drawn size / 256.
var engineAnchor = [60]struct{ x, y float32 }{
	{-91.0, 0.0}, {-87.0, 9.1}, {-83.1, 17.7}, {-78.0, 25.3}, {-73.1, 32.5}, {-68.0, 39.2},
	{-61.9, 45.0}, {-56.1, 50.5}, {-50.2, 55.7}, {-43.5, 59.9}, {-35.8, 61.9}, {-28.5, 63.9},
	{-21.2, 65.1}, {-14.0, 66.0}, {-7.0, 66.1}, {-0.0, 67.0}, {7.1, 67.1}, {14.0, 66.0},
	{21.5, 66.1}, {29.1, 65.3}, {36.5, 63.2}, {43.5, 59.9}, {49.5, 55.0}, {56.9, 51.2},
	{63.9, 46.4}, {70.1, 40.5}, {76.3, 34.0}, {81.3, 26.4}, {84.1, 17.9}, {89.0, 9.4},
	{94.5, 0.0}, {96.5, -10.1}, {96.3, -20.5}, {94.2, -30.6}, {90.4, -40.3}, {85.7, -49.5},
	{80.1, -58.2}, {72.8, -65.6}, {65.6, -72.8}, {57.3, -78.9}, {48.5, -84.0}, {39.3, -88.2},
	{29.7, -91.3}, {19.9, -93.4}, {9.9, -94.5}, {0.0, -95.0}, {-9.9, -94.5}, {-19.9, -93.4},
	{-29.4, -90.4}, {-38.8, -87.2}, {-48.0, -83.1}, {-56.7, -78.1}, {-64.6, -71.7}, {-71.7, -64.6},
	{-78.9, -57.3}, {-84.0, -48.5}, {-89.1, -39.7}, {-92.3, -30.0}, {-94.4, -20.1}, {-94.5, -9.9},
}

const (
	throttleUpTau   = 0.18 // spool-up: fast, feels responsive
	throttleDownTau = 0.55 // spin-down: slow, like cooling metal

	hoverInTau     = 0.9   // hover fades in gently once idle
	hoverOutTau    = 0.22  // and settles quickly when thrust begins
	hoverFrequency = 0.35  // Hz; ~2.9s per calm bob cycle
	hoverAmplitude = 0.014 // fraction of ship size (±2.2px at 160px)

	puffCap          = 40
	puffBaseInterval = 0.045 // seconds between puffs at full throttle
	puffLife         = 0.55  // seconds until a puff has fully faded
)

// trailPuff is one emitted exhaust ember, recorded in the caller's coordinate
// space (world units for the connected game, fixture units for the showcase)
// so it stays behind as the ship moves on.
type trailPuff struct {
	x, y, vx, vy float32
	born         float64 // shipFX clock seconds
}

type shipFX struct {
	throttle   float64 // 0..1 smoothed engine envelope
	hoverAmp   float64 // 0..1 smoothed hover envelope
	hoverPhase float64 // continuous; envelope handles pops
	seed       float64 // per-ship variation for flame turbulence
	clock      float64 // own wall-clock-driven time so reduced effects age out
	lastEmit   float64

	puffs [puffCap]trailPuff
	head  int
	count int
}

func newShipFX(id string) *shipFX {
	seed := 0
	for _, c := range id {
		seed = seed*31 + int(c)
	}
	return &shipFX{seed: float64(seed%628) / 100.0}
}

// advance smooths the throttle and hover envelopes toward their targets.
// Flying ramps the engine up fast and lets it cool slowly; the hover does the
// opposite so the ship settles before it starts bobbing.
func (f *shipFX) advance(flying bool, dt float64, reduced bool) {
	throttleTarget := 0.0
	if flying {
		throttleTarget = 1.0
	}
	tau := throttleDownTau
	if throttleTarget > f.throttle {
		tau = throttleUpTau
	}
	f.throttle += (throttleTarget - f.throttle) * (1 - math.Exp(-dt/tau))

	hoverTarget := 1.0
	if flying || reduced {
		hoverTarget = 0.0
	}
	htau := hoverInTau
	if hoverTarget < f.hoverAmp {
		htau = hoverOutTau
	}
	f.hoverAmp += (hoverTarget - f.hoverAmp) * (1 - math.Exp(-dt/htau))
	f.hoverPhase = math.Mod(f.hoverPhase+dt*2*math.Pi*hoverFrequency, 2*math.Pi)
	f.clock += dt
}

// emitPuff records one exhaust ember drifting out of the nozzle. Emission
// thins out as the throttle spins down and stops below a quarter throttle.
func (f *shipFX) emitPuff(x, y, dirX, dirY, drift float32, reduced bool) {
	if f.throttle < 0.25 || reduced {
		return
	}
	interval := puffBaseInterval / math.Max(f.throttle, 0.3)
	if f.clock-f.lastEmit < interval {
		return
	}
	f.lastEmit = f.clock
	f.puffs[f.head] = trailPuff{x: x, y: y, vx: dirX * drift, vy: dirY * drift, born: f.clock}
	f.head = (f.head + 1) % puffCap
	if f.count < puffCap {
		f.count++
	}
}

// bobOffset is the current visual hover displacement in screen pixels. It is
// applied only to drawn positions, never to authoritative state.
func (f *shipFX) bobOffset(size float32) float32 {
	return float32(math.Sin(f.hoverPhase)*f.hoverAmp) * size * hoverAmplitude
}

// engineEmitter returns an authored hull socket rotated with the exact sprite
// frame. The scout is ship 023, whose original 60 measured anchors already fit
// especially well; the other silhouettes use their own stable frame-zero
// socket instead of inheriting that much longer hull's exhaust position.
type shipSocket struct{ forward, lateral float32 }

func engineEmitter(shipDefinitionID string, frame int, size float32) (float32, float32) {
	frame = ((frame % spriteSheetFrames) + spriteSheetFrames) % spriteSheetFrames
	if shipDefinitionID == "prototype_scout" {
		a := engineAnchor[frame]
		// The newly imported 023 sheet deliberately renders 9% smaller than the
		// original starter sheet these anchors were measured against.
		s := size / 256.0 * .91
		return a.x * s, a.y * s
	}
	local := shipSocket{forward: -.32}
	switch shipDefinitionID {
	case "starter": // compact ship 024
		local = shipSocket{forward: -.235, lateral: .015}
	case "prototype_hauler": // broad ship 021
		local = shipSocket{forward: -.345}
	case "prototype_deep_miner": // large ship 025
		local = shipSocket{forward: -.355}
	}
	return rotateShipSocket(frame, size, local.forward, local.lateral)
}

// engineDirection returns the normalized rear direction for a frame — the way
// exhaust leaves the nozzle, in screen orientation.
func engineDirection(frame int) (float32, float32) {
	angle := float64(((frame%spriteSheetFrames)+spriteSheetFrames)%spriteSheetFrames) * 2 * math.Pi / spriteSheetFrames
	return -float32(math.Cos(angle)), float32(math.Sin(angle))
}

func rotateShipSocket(frame int, size, forward, lateral float32) (float32, float32) {
	angle := float64(((frame%spriteSheetFrames)+spriteSheetFrames)%spriteSheetFrames) * 2 * math.Pi / spriteSheetFrames
	fx, fy := float32(math.Cos(angle)), -float32(math.Sin(angle))
	lx, ly := -fy, fx
	return (fx*forward + lx*lateral) * size, (fy*forward + ly*lateral) * size
}

var trailWhiteImage *ebiten.Image

func whitePixel() *ebiten.Image {
	if trailWhiteImage == nil {
		trailWhiteImage = ebiten.NewImage(1, 1)
		trailWhiteImage.Fill(color.White)
	}
	return trailWhiteImage
}

// drawTrail renders the exhaust as a compact flame tongue at the nozzle plus
// fading ember puffs left behind along the flight path. One DrawTriangles
// call for the flame, one additive glow stamp per live puff.
func (f *shipFX) drawTrail(dst *ebiten.Image, mapPoint func(x, y float32) (float32, float32), emitterX, emitterY float32, frame int, size, throttle float32, fxTime float64) {
	if throttle < 0.03 {
		return
	}
	ex, ey := mapPoint(emitterX, emitterY)
	dirX, dirY := engineDirection(frame)

	verts, indices := buildFlameMesh(ex, ey, dirX, dirY, size, throttle, float32(f.seed), fxTime)
	op := &ebiten.DrawTrianglesOptions{Blend: ebiten.BlendLighter, ColorScaleMode: ebiten.ColorScaleModePremultipliedAlpha, AntiAlias: true}
	dst.DrawTriangles(verts, indices, whitePixel(), op)

	// Hot nozzle flash tying the flame to the hull.
	flicker := float32(0.85 + 0.15*math.Sin(fxTime*1.5))
	drawGlow(dst, ex+dirX*size*.012, ey+dirY*size*.012, size*0.095*(0.92+0.08*flicker), 1.0, 0.48, 0.14, 0.23*throttle*flicker)

	// Ember puffs stay where they were emitted and fade out — the actual
	// trail left behind the ship.
	for i := 0; i < f.count; i++ {
		p := f.puffs[i]
		age := f.clock - p.born
		if age < 0 || age > puffLife {
			continue
		}
		u := float32(age / puffLife)
		x, y := mapPoint(p.x+p.vx*float32(age), p.y+p.vy*float32(age))
		diameter := size * (0.10*(1-u) + 0.03)
		alpha := 0.43 * float32(math.Pow(float64(1-u), 1.7)) * float32(math.Min(1, f.throttle*1.5))
		r := 1.00 - 0.45*u
		g := 0.55 - 0.43*u
		b := 0.18 - 0.13*u
		drawGlow(dst, x, y, diameter, r, g, b, alpha)
	}
}

// buildFlameMesh builds the nozzle flame: a short orange body with a
// white-gold core, shimmering, with a flicking tip. Kept separate from the
// draw call so it stays testable.
func buildFlameMesh(ex, ey, dirX, dirY, size, throttle, seed float32, fxTime float64) ([]ebiten.Vertex, []uint16) {
	const segments = 4
	flicker := float32(0.9 + 0.1*math.Sin(float64(fxTime)*23+float64(seed)))
	length := size * 0.26 * flicker
	nx, ny := -dirY, dirX

	layers := []struct {
		width   float32
		r, g, b float32
		alpha   float32
		throat  float32
	}{
		{0.108, 1.0, 0.45, 0.12, 0.50, 0.62}, // orange body
		{0.050, 1.0, 0.82, 0.50, 0.70, 0.28}, // white-gold core
	}
	verts := make([]ebiten.Vertex, 0, 2*(segments+1)*len(layers))
	indices := make([]uint16, 0, 6*segments*len(layers))
	base := 0
	for _, layer := range layers {
		for i := 0; i <= segments; i++ {
			u := float32(i) / segments
			// Only the tip wavers; the nozzle stays pinned.
			wob := float32(math.Sin(float64(fxTime)*19+float64(seed)*2)) * size * 0.012 * u * u
			cx := ex + dirX*length*u + nx*wob
			cy := ey + dirY*length*u + ny*wob
			shimmer := float32(0.78 + 0.22*math.Sin(float64(u)*14-float64(fxTime)*11+float64(seed)))
			entrance := layer.throat + (1-layer.throat)*min(u/.25, 1)
			alpha := layer.alpha * entrance * throttle * shimmer * float32(math.Pow(float64(1-u), 1.3))
			w := size * layer.width * entrance * float32(math.Pow(float64(1-u), 0.8))
			verts = append(verts,
				ebiten.Vertex{DstX: cx - nx*w/2, DstY: cy - ny*w/2, SrcX: 0, SrcY: 0, ColorR: layer.r * alpha, ColorG: layer.g * alpha, ColorB: layer.b * alpha, ColorA: alpha},
				ebiten.Vertex{DstX: cx + nx*w/2, DstY: cy + ny*w/2, SrcX: 0, SrcY: 0, ColorR: layer.r * alpha, ColorG: layer.g * alpha, ColorB: layer.b * alpha, ColorA: alpha})
			if i > 0 {
				b := uint16(base + 2*(i-1))
				indices = append(indices, b, b+1, b+2, b+1, b+3, b+2)
			}
		}
		base += 2 * (segments + 1)
	}
	return verts, indices
}
