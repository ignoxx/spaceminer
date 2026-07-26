package ebitenapp

import (
	"image"
	"image/color"
	"math"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/vector"
)

// This file renders the client-side mining effects: the scanning mining
// laser, molten debris flying back to the ship, and asteroid damage-stage
// bursts. Everything here is visual only and intentionally per-client — no
// state is shared or synchronized.

const (
	miningStagePristine = iota
	miningStageCracked
	miningStageCrumbling
)

// miningStageFor maps remaining-HP fraction to a damage stage.
func miningStageFor(hpFraction float32) int {
	switch {
	case hpFraction > 0.66:
		return miningStagePristine
	case hpFraction > 0.33:
		return miningStageCracked
	default:
		return miningStageCrumbling
	}
}

const (
	maxPebbles = 28
	maxChunks  = 20
	maxSparks  = 32
	maxScars   = 48
)

// pebbleSpeedScale converts beam length into debris flight speed so rocks
// take roughly half a second to reach the ship regardless of distance.
const pebbleFlightSeconds = 0.55

type pebble struct {
	x, y, vx, vy float32
	age, life    float64
	size, hot    float32
	alive        bool
}

type chunk struct {
	x, y, vx, vy float32
	age, life    float64
	size         float32
	rot, spin    float32
	alive        bool
}

type spark struct {
	x, y, vx, vy float32
	age, life    float64
	length       float32
	alive        bool
}

// surfaceScar is stored in asteroid-local coordinates. This keeps the cut
// attached to the rendered rock while its presentation bob and mining shake
// move the asteroid on screen.
type surfaceScar struct {
	x0, y0, x1, y1 float32
	age, life      float64
	width          float32
	alive          bool
}

// miningFX is the per ship→asteroid pair effect state. Positions are stored
// so the effect can finish its animations (debris homing, chunks, ring) after
// mining stops — it dies only once fully drained.
type miningFX struct {
	seed     float64
	rng      uint32
	spawnAcc float64

	mining    bool
	beamAlpha float64 // 1 while lasering; quick fade when mining stops
	stage     int

	shipID       string
	asteroidID   string
	shipX, shipY float32
	astX, astY   float32
	radius       float32

	pebbles [maxPebbles]pebble
	chunks  [maxChunks]chunk
	sparks  [maxSparks]spark
	scars   [maxScars]surfaceScar

	scarCursor               int
	scarAcc                  float64
	lastImpactX, lastImpactY float32
	hasLastImpact            bool

	ring         float64 // seconds since a stage-crossing ring started; negative = off
	ringX, ringY float32
	flash        float64 // beam overpower flash, decays to 0
	intake       float64 // ship-side blink when a pebble arrives
	depletion    float64 // seconds since the depletion burst; negative = off
	depletedOnce bool
}

func newMiningFX(key string) *miningFX {
	seed := uint32(2166136261)
	for i := 0; i < len(key); i++ {
		seed = seed*16777619 ^ uint32(key[i])
	}
	if seed == 0 {
		seed = 1
	}
	return &miningFX{seed: float64(seed%628) / 100.0, rng: seed, ring: -1, depletion: -1}
}

func (f *miningFX) next() float32 {
	// xorshift32: cheap per-client randomness for debris jitter.
	f.rng ^= f.rng << 13
	f.rng ^= f.rng >> 17
	f.rng ^= f.rng << 5
	return float32(f.rng) / float32(1<<32)
}

// impactAt is the scanning wander of the beam impact over the asteroid face:
// two layered Lissajous curves, clamped to the rock. Pure function of time so
// the update pass and the draw pass agree.
func (f *miningFX) impactAt(t float64, radius float32) (float32, float32) {
	s := f.seed
	x := math.Sin(t*1.13+s)*0.62 + math.Sin(t*0.47+s*1.7)*0.38
	y := math.Cos(t*0.91+s*2.3)*0.62 + math.Sin(t*0.53+s*0.9)*0.38
	r := radius * 0.5
	return float32(x) * r, float32(y) * r
}

// shakeOffset is the micro-vibration of an asteroid being mined. Amplitude
// grows with damage stage as the rock comes apart.
func (f *miningFX) shakeOffset(t float64, stage int) (float32, float32) {
	amp := 0.5 + 0.45*float64(stage)
	return float32(math.Sin(t*27+f.seed) * amp), float32(math.Cos(t*31+f.seed*2.1) * amp)
}

// triggerStageBurst fires the dopamine kick for crossing into a new damage
// stage: ring flash, beam flash, and rock chunks blasted outward.
func (f *miningFX) triggerStageBurst(ax, ay float32, t float64, big bool) {
	f.ring = 0
	f.ringX, f.ringY = ax, ay
	f.flash = 1
	count := 9
	speed := float32(70)
	if big {
		count = 16
		speed = 110
	}
	for i := 0; i < count; i++ {
		c := &f.chunks[i%maxChunks]
		angle := float64(f.next()) * 2 * math.Pi
		v := speed * (0.6 + 0.8*f.next())
		*c = chunk{
			x: ax, y: ay,
			vx: float32(math.Cos(angle)) * v, vy: float32(math.Sin(angle)) * v,
			life: 0.6 + 0.5*float64(f.next()), size: 2 + 3*f.next(),
			spin: (f.next() - 0.5) * 12, alive: true,
		}
	}
}

// triggerDepletionBurst is deliberately distinct from a damage-stage pop:
// mineral sparks shear out along with heavier rock fragments, followed by a
// restrained double shockwave. It is visual-only and idempotent for a mining
// pair so an unchanged depleted snapshot cannot repeatedly fire it.
func (f *miningFX) triggerDepletionBurst(ax, ay float32) {
	if f.depletedOnce {
		return
	}
	f.depletedOnce = true
	f.depletion = 0
	f.ring = 0
	f.ringX, f.ringY = ax, ay
	f.flash = 1
	for i := range f.chunks {
		angle := float64(f.next()) * 2 * math.Pi
		v := float32(80 + 100*f.next())
		f.chunks[i] = chunk{
			x: ax, y: ay,
			vx: float32(math.Cos(angle)) * v, vy: float32(math.Sin(angle)) * v,
			life: 0.75 + 0.65*float64(f.next()), size: 2.5 + 4.5*f.next(),
			spin: (f.next() - 0.5) * 15, alive: true,
		}
	}
	for i := range f.sparks {
		angle := float64(f.next()) * 2 * math.Pi
		v := float32(125 + 185*f.next())
		f.sparks[i] = spark{
			x: ax, y: ay,
			vx: float32(math.Cos(angle)) * v, vy: float32(math.Sin(angle)) * v,
			life: 0.22 + 0.38*float64(f.next()), length: 5 + 11*f.next(), alive: true,
		}
	}
}

// advance simulates the effect for one tick. While mining it spawns molten
// pebbles at the impact point; once mining stops it only lets what is already
// flying finish — no new debris, and the beam fades out quickly.
func (f *miningFX) advance(dt float64, shipX, shipY, impactX, impactY float32, stage int, t float64, mining bool) {
	f.mining = mining
	if mining {
		f.beamAlpha = math.Min(1, f.beamAlpha+dt/0.12)
	} else {
		f.beamAlpha = math.Max(0, f.beamAlpha-dt/0.18)
	}
	if mining && f.beamAlpha > 0.5 {
		f.spawnAcc += dt * (8 + 2.5*float64(stage))
	}
	localImpactX, localImpactY := impactX-f.astX, impactY-f.astY
	if mining && f.beamAlpha > 0.2 {
		f.scarAcc += dt
		if !f.hasLastImpact {
			f.lastImpactX, f.lastImpactY = localImpactX, localImpactY
			f.hasLastImpact = true
		}
		// Sample frequently enough to read as a continuous laser cut, while a
		// fixed ring buffer bounds both memory and update cost.
		for f.scarAcc >= 0.045 {
			f.scarAcc -= 0.045
			dx, dy := localImpactX-f.lastImpactX, localImpactY-f.lastImpactY
			if dx*dx+dy*dy > 0.03 {
				f.scars[f.scarCursor] = surfaceScar{
					x0: f.lastImpactX, y0: f.lastImpactY, x1: localImpactX, y1: localImpactY,
					life: 1.45, width: 1.15 + .55*f.next(), alive: true,
				}
				f.scarCursor = (f.scarCursor + 1) % len(f.scars)
			}
			f.lastImpactX, f.lastImpactY = localImpactX, localImpactY
		}
	} else {
		f.hasLastImpact = false
		f.scarAcc = 0
	}
	beamLength := float32(math.Hypot(float64(shipX-impactX), float64(shipY-impactY)))
	cruise := beamLength / pebbleFlightSeconds
	for f.spawnAcc >= 1 {
		f.spawnAcc--
		for i := range f.pebbles {
			p := &f.pebbles[i]
			if p.alive {
				continue
			}
			angle := float64(f.next()) * 2 * math.Pi
			pop := 26 + 40*f.next()
			*p = pebble{
				x: impactX + (f.next()-0.5)*6, y: impactY + (f.next()-0.5)*6,
				vx: float32(math.Cos(angle)) * pop, vy: float32(math.Sin(angle)) * pop,
				life: 2.2, size: 2.0 + 2.2*f.next(), hot: 1, alive: true,
			}
			break
		}
	}
	accel := cruise * 1.6
	for i := range f.pebbles {
		p := &f.pebbles[i]
		if !p.alive {
			continue
		}
		p.age += dt
		dx, dy := shipX-p.x, shipY-p.y
		d := float32(math.Hypot(float64(dx), float64(dy)))
		if d < 8 {
			p.alive = false
			f.intake = 0.22
			continue
		}
		if p.age > p.life {
			p.alive = false
			continue
		}
		p.vx += dx / d * accel * float32(dt)
		p.vy += dy / d * accel * float32(dt)
		if speed := float32(math.Hypot(float64(p.vx), float64(p.vy))); speed > cruise {
			p.vx, p.vy = p.vx/speed*cruise, p.vy/speed*cruise
		}
		p.x += p.vx * float32(dt)
		p.y += p.vy * float32(dt)
		p.hot = float32(math.Max(0, 1-p.age*1.6))
	}
	for i := range f.chunks {
		c := &f.chunks[i]
		if !c.alive {
			continue
		}
		c.age += dt
		if c.age > c.life {
			c.alive = false
			continue
		}
		drag := float32(math.Pow(0.35, dt))
		c.vx, c.vy = c.vx*drag, c.vy*drag
		c.x += c.vx * float32(dt)
		c.y += c.vy * float32(dt)
		c.rot += c.spin * float32(dt)
	}
	for i := range f.sparks {
		s := &f.sparks[i]
		if !s.alive {
			continue
		}
		s.age += dt
		if s.age > s.life {
			s.alive = false
			continue
		}
		drag := float32(math.Pow(0.18, dt))
		s.vx, s.vy = s.vx*drag, s.vy*drag
		s.x += s.vx * float32(dt)
		s.y += s.vy * float32(dt)
	}
	for i := range f.scars {
		scar := &f.scars[i]
		if !scar.alive {
			continue
		}
		scar.age += dt
		if scar.age >= scar.life {
			scar.alive = false
		}
	}
	if f.ring >= 0 {
		f.ring += dt
		if f.ring > 0.5 {
			f.ring = -1
		}
	}
	f.flash = math.Max(0, f.flash-dt*4)
	f.intake = math.Max(0, f.intake-dt)
	if f.depletion >= 0 {
		f.depletion += dt
		if f.depletion > 0.72 {
			f.depletion = -1
		}
	}
}

// depleted reports the effect is fully drained and can be discarded: mining
// stopped, beam faded, and every particle finished its animation.
func (f *miningFX) depleted() bool {
	if f.mining || f.beamAlpha > 0.02 || f.ring >= 0 || f.intake > 0 || f.depletion >= 0 {
		return false
	}
	for i := range f.pebbles {
		if f.pebbles[i].alive {
			return false
		}
	}
	for i := range f.chunks {
		if f.chunks[i].alive {
			return false
		}
	}
	for i := range f.sparks {
		if f.sparks[i].alive {
			return false
		}
	}
	for i := range f.scars {
		if f.scars[i].alive {
			return false
		}
	}
	return true
}

var softDotImage *ebiten.Image

// softDot is a small radial-gradient sprite used for all additive glows.
func softDot() *ebiten.Image {
	if softDotImage == nil {
		const n = 32
		img := image.NewRGBA(image.Rect(0, 0, n, n))
		for y := 0; y < n; y++ {
			for x := 0; x < n; x++ {
				d := math.Hypot(float64(x-n/2)+0.5, float64(y-n/2)+0.5) / (n / 2)
				a := math.Max(0, 1-d)
				img.SetRGBA(x, y, color.RGBA{R: 255, G: 255, B: 255, A: uint8(255 * a * a)})
			}
		}
		softDotImage = ebiten.NewImageFromImage(img)
	}
	return softDotImage
}

// drawGlow stamps one additive soft dot. alpha carries the intensity.
func drawGlow(dst *ebiten.Image, x, y, diameter float32, r, g, b, alpha float32) {
	if alpha <= 0.003 || diameter <= 0 {
		return
	}
	op := &ebiten.DrawImageOptions{Blend: ebiten.BlendLighter, Filter: ebiten.FilterLinear}
	op.ColorScale.Scale(alpha*r, alpha*g, alpha*b, alpha)
	op.GeoM.Scale(float64(diameter)/32, float64(diameter)/32)
	op.GeoM.Translate(float64(x-diameter/2), float64(y-diameter/2))
	dst.DrawImage(softDot(), op)
}

// drawBeam renders the scanning mining laser plus its impact flare and melt
// glow. (ix, iy) is the impact point; the beam runs from the ship to it.
// beamScale fades the whole beam when mining stops.
func (f *miningFX) drawBeam(dst *ebiten.Image, fromX, fromY, ix, iy float32, radius float32, t float64, beamScale float32) {
	verts, indices := buildBeamMesh(fromX, fromY, ix, iy, t, f.seed, f.flash, beamScale)
	op := &ebiten.DrawTrianglesOptions{Blend: ebiten.BlendLighter, ColorScaleMode: ebiten.ColorScaleModePremultipliedAlpha, AntiAlias: true}
	dst.DrawTriangles(verts, indices, whitePixel(), op)

	// Keep the contact bloom local enough that the asteroid's palette, normal
	// lighting, and target brackets remain legible while mining. The previous
	// three large additive stamps could bleach the whole rock into a white
	// square with a warm box-like halo.
	flick := float32(0.85 + 0.15*math.Sin(t*13+f.seed))
	drawGlow(dst, ix, iy, radius*0.48*flick, 1.0, 0.31, 0.07, (0.08+0.05*float32(f.flash))*beamScale)
	drawGlow(dst, ix, iy, radius*0.24, 0.26, 0.82, 0.92, 0.16*beamScale)
	drawGlow(dst, ix, iy, max(3, radius*0.075*flick), 0.72, 0.94, 1.0, 0.30*beamScale)
}

// drawSurfaceHeat renders the actual recent path of the wandering contact
// point. Each segment cools from a white-orange core into a dim ember instead
// of showing unrelated, pre-authored radial fissures.
func (f *miningFX) drawSurfaceHeat(dst *ebiten.Image, ax, ay, radius float32, stage int, t float64) {
	_ = radius
	_ = t
	for i := range f.scars {
		scar := &f.scars[i]
		if !scar.alive {
			continue
		}
		life := float32(1 - scar.age/scar.life)
		heat := life * life
		stageBoost := float32(1) + .10*float32(stage)
		x0, y0 := ax+scar.x0, ay+scar.y0
		x1, y1 := ax+scar.x1, ay+scar.y1
		outer := color.RGBA{R: 255, G: 62, B: 12, A: uint8(105 * heat)}
		core := color.RGBA{R: 255, G: uint8(118 + 92*heat), B: uint8(30 + 125*heat), A: uint8(225 * heat)}
		vector.StrokeLine(dst, x0, y0, x1, y1, scar.width*3.3*stageBoost, outer, true)
		vector.StrokeLine(dst, x0, y0, x1, y1, scar.width*stageBoost, core, true)
	}
}

// drawDebris renders molten pebbles, stage-burst chunks, the expanding stage
// ring, and the ship-side intake blink.
func (f *miningFX) drawDebris(dst *ebiten.Image, mapPoint func(x, y float32) (float32, float32), shipX, shipY float32) {
	var vertexStore [3 * (maxPebbles + maxChunks)]ebiten.Vertex
	var indexStore [3 * (maxPebbles + maxChunks)]uint16
	verts := vertexStore[:0]
	indices := indexStore[:0]
	push := func(x, y, size, rot, r, g, b, a float32) {
		// Irregular triangle shard.
		base := uint16(len(verts))
		for k := 0; k < 3; k++ {
			ang := float64(rot) + float64(k)*2.094 + float64(base%7)*0.35
			rad := float64(size) * (0.8 + 0.45*math.Sin(float64(base)*3.7+float64(k)*1.3))
			verts = append(verts, ebiten.Vertex{
				DstX: x + float32(math.Cos(ang)*rad), DstY: y + float32(math.Sin(ang)*rad),
				SrcX: 0, SrcY: 0, ColorR: r, ColorG: g, ColorB: b, ColorA: a,
			})
		}
		indices = append(indices, base, base+1, base+2)
	}
	for i := range f.pebbles {
		p := &f.pebbles[i]
		if !p.alive {
			continue
		}
		x, y := mapPoint(p.x, p.y)
		fade := float32(math.Min(1, (p.life-p.age)*4))
		// Molten orange cools to grey rock.
		r := 0.45 + 0.55*p.hot
		g := 0.42 + 0.20*p.hot
		b := 0.40 - 0.28*p.hot
		push(x, y, p.size, float32(p.age)*3, r, g, b, fade)
	}
	for i := range f.chunks {
		c := &f.chunks[i]
		if !c.alive {
			continue
		}
		x, y := mapPoint(c.x, c.y)
		fade := float32(1 - c.age/c.life)
		push(x, y, c.size, c.rot, 0.55, 0.48, 0.44, fade)
	}
	if len(indices) > 0 {
		dst.DrawTriangles(verts, indices, whitePixel(), &ebiten.DrawTrianglesOptions{AntiAlias: true})
	}
	for i := range f.sparks {
		s := &f.sparks[i]
		if !s.alive {
			continue
		}
		fade := float32(1 - s.age/s.life)
		x, y := mapPoint(s.x, s.y)
		speed := float32(math.Hypot(float64(s.vx), float64(s.vy)))
		if speed < 1 {
			continue
		}
		dx, dy := s.vx/speed*s.length*fade, s.vy/speed*s.length*fade
		vector.StrokeLine(dst, x-dx, y-dy, x, y, 1.15, color.RGBA{R: 255, G: 168, B: 48, A: uint8(235 * fade)}, true)
	}
	if f.ring >= 0 {
		u := float32(f.ring / 0.5)
		x, y := mapPoint(f.ringX, f.ringY)
		ringColor := color.RGBA{R: 120, G: 240, B: 255, A: uint8(200 * (1 - u))}
		if f.depletion >= 0 {
			ringColor = color.RGBA{R: 255, G: 150, B: 48, A: uint8(220 * (1 - u))}
		}
		vector.StrokeCircle(dst, x, y, 6+u*52, 2.5*(1-u), ringColor, true)
	}
	if f.depletion >= 0 {
		u := float32(f.depletion / .72)
		x, y := mapPoint(f.ringX, f.ringY)
		if u < 1 {
			vector.StrokeCircle(dst, x, y, 10+u*78, 2.0*(1-u), color.RGBA{R: 90, G: 225, B: 255, A: uint8(150 * (1 - u))}, true)
			drawGlow(dst, x, y, 28+u*54, 1.0, .34, .06, .18*(1-u))
		}
	}
	if f.intake > 0 {
		drawGlow(dst, shipX, shipY, 26*float32((0.22-f.intake)/0.22)+10, 0.4, 0.95, 1.0, float32(f.intake)*2.2)
	}
}

// buildBeamMesh builds the three-layer laser: wide cyan glow, mid beam, and a
// white-hot core, with energy pulses traveling from the ship into the rock.
func buildBeamMesh(fromX, fromY, toX, toY float32, t, seed, flash float64, alphaScale float32) ([]ebiten.Vertex, []uint16) {
	const segments = 10
	dx, dy := toX-fromX, toY-fromY
	l := float32(math.Hypot(float64(dx), float64(dy)))
	if l < 1e-4 {
		return nil, nil
	}
	nx, ny := -dy/l, dx/l
	layers := []struct {
		width   float32
		r, g, b float32
		alpha   float32
	}{
		{10.0, 0.28, 0.88, 0.89, 0.22},
		{4.2, 0.30, 0.90, 0.92, 0.55},
		{1.8, 0.85, 1.00, 1.00, 0.95},
	}
	verts := make([]ebiten.Vertex, 0, 2*(segments+1)*len(layers))
	indices := make([]uint16, 0, 6*segments*len(layers))
	base := 0
	for _, layer := range layers {
		width := layer.width * float32(0.9+0.1*math.Sin(t*23+seed)) * float32(1+flash*0.8)
		for i := 0; i <= segments; i++ {
			u := float32(i) / segments
			cx, cy := fromX+dx*u, fromY+dy*u
			// Energy pulses flow into the rock; the beam also flares near the
			// impact point.
			pulse := float32(0.75 + 0.25*math.Sin(float64(u)*9-t*7+seed))
			flare := float32(1) + u*0.9*float32(flash)
			alpha := layer.alpha * pulse * flare * alphaScale
			w := width * (0.85 + 0.3*u)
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
