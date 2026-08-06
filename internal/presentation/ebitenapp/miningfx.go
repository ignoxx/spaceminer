package ebitenapp

import (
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
	maxPebbles     = 28
	maxChunks      = 20
	maxSparks      = 32
	maxScars       = 96
	maxMiningBeams = 3
)

// pebbleSpeedScale converts beam length into debris flight speed so rocks
// take roughly half a second to reach the ship regardless of distance.
const pebbleFlightSeconds = 0.55

// interceptAim solves for the point where a rock moving at speed c will meet a
// ship at (sx, sy) moving with velocity (vx, vy), given the rock starts at
// (px, py). Aiming at this point lets collected debris fly into the moving
// ship instead of trailing behind its path. For a stationary ship it reduces
// to the ship's own position.
func interceptAim(px, py, sx, sy, vx, vy, c float32) (float32, float32) {
	rx, ry := sx-px, sy-py
	a := vx*vx + vy*vy - c*c
	b := 2 * (rx*vx + ry*vy)
	d := rx*rx + ry*ry
	disc := b*b - 4*a*d
	if a >= 0 || disc < 0 {
		return sx, sy
	}
	t := (-b - float32(math.Sqrt(float64(disc)))) / (2 * a)
	if t <= 0 {
		return sx, sy
	}
	return sx + vx*t, sy + vy*t
}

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

type miningVisualStyle struct {
	pathMode                         uint8
	beamOuter, beamMid, beamCore     [3]float32
	scarOuter, scarCore, spark, rock color.RGBA
}

func miningVisualStyleFor(biomeID, familyID string) miningVisualStyle {
	style := miningVisualStyle{
		beamOuter: [3]float32{.28, .88, .89}, beamMid: [3]float32{.30, .90, .92}, beamCore: [3]float32{.85, 1, 1},
		scarOuter: color.RGBA{R: 255, G: 62, B: 12, A: 105}, scarCore: color.RGBA{R: 255, G: 205, B: 110, A: 225},
		spark: color.RGBA{R: 255, G: 168, B: 48, A: 235}, rock: color.RGBA{R: 140, G: 122, B: 112, A: 255},
	}
	switch biomeID {
	case "crystal_reach":
		style.pathMode = 1
		style.beamOuter, style.beamMid = [3]float32{.52, .25, 1}, [3]float32{.80, .38, 1}
		style.scarOuter, style.scarCore = color.RGBA{R: 116, G: 45, B: 255, A: 120}, color.RGBA{R: 231, G: 184, B: 255, A: 235}
		style.spark = color.RGBA{R: 172, G: 110, B: 255, A: 240}
	case "ember_expanse":
		style.pathMode = 2
		style.beamOuter, style.beamMid = [3]float32{1, .18, .02}, [3]float32{1, .52, .04}
		style.scarOuter, style.scarCore = color.RGBA{R: 255, G: 38, B: 4, A: 135}, color.RGBA{R: 255, G: 225, B: 92, A: 245}
	case "iron_frontier":
		style.pathMode = 3
		style.beamOuter, style.beamMid = [3]float32{.72, .35, .08}, [3]float32{1, .67, .19}
		style.scarOuter, style.scarCore = color.RGBA{R: 154, G: 61, B: 16, A: 120}, color.RGBA{R: 255, G: 188, B: 78, A: 230}
		style.rock = color.RGBA{R: 126, G: 132, B: 128, A: 255}
	case "ion_bloom":
		style.pathMode = 4
		style.beamOuter, style.beamMid = [3]float32{.16, .75, 1}, [3]float32{1, .20, .64}
		style.scarOuter, style.scarCore = color.RGBA{R: 30, G: 188, B: 255, A: 125}, color.RGBA{R: 255, G: 126, B: 223, A: 240}
		style.spark = color.RGBA{R: 90, G: 225, B: 255, A: 245}
	case "ashfall_verge":
		style.pathMode = 5
		style.beamOuter, style.beamMid = [3]float32{.50, .16, .04}, [3]float32{.95, .42, .10}
		style.scarOuter, style.scarCore = color.RGBA{R: 104, G: 42, B: 20, A: 120}, color.RGBA{R: 255, G: 145, B: 54, A: 225}
		style.rock = color.RGBA{R: 82, G: 76, B: 72, A: 255}
	case "verdigris_shoals":
		style.pathMode = 6
		style.beamOuter, style.beamMid = [3]float32{.04, .62, .52}, [3]float32{.86, .48, .14}
		style.scarOuter, style.scarCore = color.RGBA{R: 8, G: 132, B: 112, A: 125}, color.RGBA{R: 255, G: 185, B: 74, A: 235}
		style.spark = color.RGBA{R: 86, G: 232, B: 190, A: 240}
	case "eventide_halo":
		style.pathMode = 7
		style.beamOuter, style.beamMid = [3]float32{.52, .34, .82}, [3]float32{.92, .76, .43}
		style.scarOuter, style.scarCore = color.RGBA{R: 105, G: 74, B: 174, A: 125}, color.RGBA{R: 255, G: 226, B: 154, A: 235}
		style.spark = color.RGBA{R: 224, G: 198, B: 255, A: 240}
	default:
		if familyID == "crystal" {
			return miningVisualStyleFor("crystal_reach", "")
		}
	}
	return style
}

func miningBeamCount(miningSpeed, drillStrength float64) int {
	switch {
	case miningSpeed >= 6.25 || drillStrength >= 24:
		return 3
	case miningSpeed >= 4.25 || drillStrength >= 12:
		return 2
	default:
		return 1
	}
}

// miningLaserHardpoints returns fixed socket positions in screen-local space
// for the exact directional frame being drawn. Frame zero faces right; the
// authored sheet then turns counter-clockwise in image coordinates.
//
// Socket layouts are measured against each authored frame-zero silhouette.
// This keeps beams attached to the hull instead of inheriting ship 023's nose
// length and starting in empty space on compact ship 024.
func miningLaserHardpoints(shipDefinitionID string, frame int, size float32, count int) ([maxMiningBeams][2]float32, int) {
	count = max(1, min(maxMiningBeams, count))
	var local [maxMiningBeams]shipSocket
	profile := miningSocketProfile(shipDefinitionID)
	switch count {
	case 1:
		local[0] = profile[0]
	case 2:
		local[0], local[1] = profile[1], profile[2]
	default:
		local = profile
	}

	var result [maxMiningBeams][2]float32
	for i := 0; i < count; i++ {
		result[i][0], result[i][1] = rotateShipSocket(frame, size, local[i].forward, local[i].lateral)
	}
	return result, count
}

func miningSocketProfile(shipDefinitionID string) [maxMiningBeams]shipSocket {
	switch shipDefinitionID {
	case "starter":
		// Compact forward plate and closely paired cutter apertures.
		return [maxMiningBeams]shipSocket{{forward: .275}, {forward: .245, lateral: -.08}, {forward: .245, lateral: .08}}
	case "prototype_hauler":
		// The hauler's two cargo outriggers are its natural broad mounts.
		return [maxMiningBeams]shipSocket{{forward: .225}, {forward: .215, lateral: -.17}, {forward: .215, lateral: .17}}
	case "prototype_deep_miner":
		// The deep miner has a dominant center bore and two outer cutters.
		return [maxMiningBeams]shipSocket{{forward: .40}, {forward: .25, lateral: -.15}, {forward: .25, lateral: .15}}
	default:
		// Ship 023 keeps the established long nose and wing-root sockets.
		return [maxMiningBeams]shipSocket{{forward: .315}, {forward: .205, lateral: -.18}, {forward: .205, lateral: .18}}
	}
}

// miningFX is the per ship→asteroid pair effect state. Positions are stored
// so the effect can finish its animations (debris homing, chunks, ring) after
// mining stops — it dies only once fully drained.
type miningFX struct {
	seed     float64
	pathSeed uint32
	rng      uint32
	spawnAcc float64

	mining    bool
	beamAlpha float64 // 1 while lasering; quick fade when mining stops
	stage     int

	shipID         string
	asteroidID     string
	shipX, shipY   float32
	shipSpeed      float32
	shipVX, shipVY float32
	astX, astY     float32
	radius         float32

	pebbles [maxPebbles]pebble
	chunks  [maxChunks]chunk
	sparks  [maxSparks]spark
	scars   [maxScars]surfaceScar

	scarCursor               int
	scarAcc                  [maxMiningBeams]float64
	lastImpactX, lastImpactY [maxMiningBeams]float32
	hasLastImpact            [maxMiningBeams]bool
	style                    miningVisualStyle
	beamCount                int

	ring           float64 // seconds since a stage-crossing ring started; negative = off
	ringX, ringY   float32
	flash          float64 // beam overpower flash, decays to 0
	intake         float64 // ship-side blink when a pebble arrives
	depletion      float64 // seconds since the depletion burst; negative = off
	depletionScale float32
	depletedOnce   bool
}

func newMiningFX(key string) *miningFX {
	seed := uint32(2166136261)
	for i := 0; i < len(key); i++ {
		seed = seed*16777619 ^ uint32(key[i])
	}
	if seed == 0 {
		seed = 1
	}
	return &miningFX{
		seed: float64(seed%628) / 100.0, pathSeed: seed, rng: seed,
		ring: -1, depletion: -1, depletionScale: 1,
		style: miningVisualStyleFor("safe_belt", "foundation"), beamCount: 1,
	}
}

func (f *miningFX) next() float32 {
	// xorshift32: cheap per-client randomness for debris jitter.
	f.rng ^= f.rng << 13
	f.rng ^= f.rng >> 17
	f.rng ^= f.rng << 5
	return float32(f.rng) / float32(1<<32)
}

func mixHash(value uint32) uint32 {
	value ^= value >> 16
	value *= 0x7feb352d
	value ^= value >> 15
	value *= 0x846ca68b
	return value ^ value>>16
}

func (f *miningFX) pathControlPoint(index int64, head int, radius float32) (float32, float32) {
	h := mixHash(f.pathSeed ^ uint32(index)*0x9e3779b9 ^ uint32(head+1)*0x85ebca6b)
	angle := float64(h%6283) / 1000
	distance := (.12 + float32((h/17)%370)/1000) * radius
	switch f.style.pathMode {
	case 1: // crystal: deliberate facets.
		angle = math.Round(angle/(math.Pi/4)) * (math.Pi / 4)
	case 2: // ember: hexagonal cutting grammar.
		angle = math.Round(angle/(math.Pi/3)) * (math.Pi / 3)
	case 3: // iron: broad horizontal grinder passes.
		return (float32(h%1000)/999 - .5) * radius * .92,
			(float32((h/1000)%5)/4 - .5) * radius * .58
	case 4: // ion: opposed electric braid.
		angle += float64(head) * math.Pi
	case 6: // verdigris: loosely spiral around the mineral face.
		angle = float64(index)*1.37 + float64(head)*2.1
	case 7: // eventide: restrained orbital cuts.
		distance = (.30 + float32((h/17)%170)/1000) * radius
	}
	return float32(math.Cos(angle)) * distance, float32(math.Sin(angle)) * distance
}

// impactAtHead follows a deterministic sequence of hashed control points with
// smooth interpolation. It feels irregular without teleporting and remains a
// pure function so update and draw always agree.
func (f *miningFX) impactAtHead(t float64, radius float32, head int) (float32, float32) {
	head = max(0, min(maxMiningBeams-1, head))
	segmentSeconds := .82 + float64(mixHash(f.pathSeed^uint32(head+1)*31)%47)/100
	progress := t/segmentSeconds + float64(head)*.37
	index := int64(math.Floor(progress))
	u := progress - float64(index)
	u = u * u * (3 - 2*u)
	x0, y0 := f.pathControlPoint(index, head, radius)
	x1, y1 := f.pathControlPoint(index+1, head, radius)
	x, y := x0+float32(u)*(x1-x0), y0+float32(u)*(y1-y0)
	limit := radius * .54
	if distance := float32(math.Hypot(float64(x), float64(y))); distance > limit {
		x, y = x/distance*limit, y/distance*limit
	}
	return x, y
}

// impactAt retains the one-head seam used by existing callers.
func (f *miningFX) impactAt(t float64, radius float32) (float32, float32) {
	return f.impactAtHead(t, radius, 0)
}

// shakeOffset is the micro-vibration of an asteroid being mined. Amplitude
// grows gently with damage stage as the rock comes apart, staying subtle so
// the cut reads as a calm tremor rather than a violent rattle.
func (f *miningFX) shakeOffset(t float64, stage int) (float32, float32) {
	amp := 0.25 + 0.18*float64(stage)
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
	f.triggerDepletionBurstSized(ax, ay, 50)
}

func (f *miningFX) triggerDepletionBurstSized(ax, ay, radius float32) {
	if f.depletedOnce {
		return
	}
	f.depletedOnce = true
	f.depletionScale = max(.8, min(2.3, radius/50))
	f.depletion = 0
	f.ring = 0
	f.ringX, f.ringY = ax, ay
	f.flash = 1
	for i := range f.scars {
		f.scars[i].alive = false
	}
	for i := range f.hasLastImpact {
		f.hasLastImpact[i] = false
	}
	for i := range f.chunks {
		angle := float64(f.next()) * 2 * math.Pi
		v := float32(80+100*f.next()) * f.depletionScale
		f.chunks[i] = chunk{
			x: ax, y: ay,
			vx: float32(math.Cos(angle)) * v, vy: float32(math.Sin(angle)) * v,
			life: .8 + .7*float64(f.next())*float64(f.depletionScale),
			size: (2.5 + 4.5*f.next()) * f.depletionScale,
			spin: (f.next() - 0.5) * 15, alive: true,
		}
	}
	for i := range f.sparks {
		angle := float64(f.next()) * 2 * math.Pi
		v := float32(125+185*f.next()) * f.depletionScale
		f.sparks[i] = spark{
			x: ax, y: ay,
			vx: float32(math.Cos(angle)) * v, vy: float32(math.Sin(angle)) * v,
			life: .24 + .42*float64(f.next()), length: (5 + 11*f.next()) * f.depletionScale, alive: true,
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
	if mining && f.beamAlpha > 0.2 {
		f.scarAcc[0] += dt
		localImpactX, localImpactY := impactX-f.astX, impactY-f.astY
		if !f.hasLastImpact[0] {
			f.lastImpactX[0], f.lastImpactY[0] = localImpactX, localImpactY
			f.hasLastImpact[0] = true
		}
		// Sample frequently enough to read as a continuous laser cut, while a
		// fixed ring buffer bounds both memory and update cost.
		for f.scarAcc[0] >= 0.045 {
			f.scarAcc[0] -= 0.045
			dx, dy := localImpactX-f.lastImpactX[0], localImpactY-f.lastImpactY[0]
			if dx*dx+dy*dy > 0.03 {
				f.scars[f.scarCursor] = surfaceScar{
					x0: f.lastImpactX[0], y0: f.lastImpactY[0], x1: localImpactX, y1: localImpactY,
					life: 4.0, width: 1.15 + .55*f.next(), alive: true,
				}
				f.scarCursor = (f.scarCursor + 1) % len(f.scars)
			}
			f.lastImpactX[0], f.lastImpactY[0] = localImpactX, localImpactY
		}
	} else {
		for i := range f.hasLastImpact {
			f.hasLastImpact[i] = false
			f.scarAcc[i] = 0
		}
	}
	beamLength := float32(math.Hypot(float64(shipX-impactX), float64(shipY-impactY)))
	// The pebble speed cap must always exceed the ship's own speed, or a moving
	// ship outruns the debris and the collected rocks never reach it. The beam
	// term keeps the stationary feel (rocks cross in roughly pebbleFlightSeconds)
	// while the ship-speed floor guarantees they can always catch up.
	cruise := max(beamLength/pebbleFlightSeconds, f.shipSpeed*1.4)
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
		// Aim at the intercept point where the rock will meet the moving ship,
		// so debris flies into the ship instead of trailing behind its path.
		// Re-aimed every frame, the point converges on the ship as the rock
		// closes.
		aimX, aimY := interceptAim(p.x, p.y, shipX, shipY, f.shipVX, f.shipVY, cruise)
		ax, ay := aimX-p.x, aimY-p.y
		ad := float32(math.Hypot(float64(ax), float64(ay)))
		if ad > 0 {
			p.vx += ax / ad * accel * float32(dt)
			p.vy += ay / ad * accel * float32(dt)
		}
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
		if f.depletion > .9+.25*float64(f.depletionScale) {
			f.depletion = -1
		}
	}
}

// recordAdditionalBeamImpacts adds independent visual cut heads after the
// primary advance. Callers keep one simulation tick while still receiving
// distinct scars from stronger mining ships.
func (f *miningFX) recordAdditionalBeamImpacts(dt float64, impacts [maxMiningBeams][2]float32, count int) {
	count = max(1, min(maxMiningBeams, count))
	f.beamCount = count
	for head := 1; head < count; head++ {
		localX, localY := impacts[head][0]-f.astX, impacts[head][1]-f.astY
		f.scarAcc[head] += dt
		if !f.hasLastImpact[head] {
			f.lastImpactX[head], f.lastImpactY[head] = localX, localY
			f.hasLastImpact[head] = true
		}
		for f.scarAcc[head] >= .045 {
			f.scarAcc[head] -= .045
			dx, dy := localX-f.lastImpactX[head], localY-f.lastImpactY[head]
			if dx*dx+dy*dy > .03 {
				f.scars[f.scarCursor] = surfaceScar{
					x0: f.lastImpactX[head], y0: f.lastImpactY[head], x1: localX, y1: localY,
					life: 4, width: 1.0 + .5*f.next(), alive: true,
				}
				f.scarCursor = (f.scarCursor + 1) % len(f.scars)
			}
			f.lastImpactX[head], f.lastImpactY[head] = localX, localY
		}
	}
	for head := count; head < maxMiningBeams; head++ {
		f.hasLastImpact[head] = false
		f.scarAcc[head] = 0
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

// drawBeam renders the scanning mining laser plus its impact flare and melt
// glow. (ix, iy) is the impact point; the beam runs from the ship to it.
// beamScale fades the whole beam when mining stops.
func (f *miningFX) drawBeam(dst *ebiten.Image, fromX, fromY, ix, iy float32, radius float32, t float64, beamScale float32) {
	verts, indices := buildStyledBeamMesh(fromX, fromY, ix, iy, t, f.seed, f.flash, beamScale, f.style)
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
		outer := f.style.scarOuter
		core := f.style.scarCore
		outer.A = uint8(float32(outer.A) * heat)
		core.A = uint8(float32(core.A) * heat)
		vector.StrokeLine(dst, x0, y0, x1, y1, scar.width*3.3*stageBoost, outer, true)
		vector.StrokeLine(dst, x0, y0, x1, y1, scar.width*stageBoost, core, true)
	}
}

// drawDebris renders molten pebbles, stage-burst chunks, the expanding stage
// ring, and the ship-side intake blink.
func (f *miningFX) drawDebris(dst *ebiten.Image, mapPoint func(x, y float32) (float32, float32), shipX, shipY float32) {
	const polygonVertices = 5
	const polygonIndices = (polygonVertices - 2) * 3
	var vertexStore [polygonVertices * (maxPebbles + maxChunks)]ebiten.Vertex
	var indexStore [polygonIndices * (maxPebbles + maxChunks)]uint16
	verts := vertexStore[:0]
	indices := indexStore[:0]
	push := func(x, y, size, rot, r, g, b, a float32) {
		// Five-sided radial debris avoids the conspicuous square pixels of the
		// previous burst while still batching the entire fragment cloud.
		base := uint16(len(verts))
		for k := 0; k < polygonVertices; k++ {
			ang := float64(rot) + float64(k)*2*math.Pi/polygonVertices + float64(base%7)*0.19
			rad := float64(size) * (0.72 + 0.31*math.Sin(float64(base)*3.7+float64(k)*1.7))
			verts = append(verts, ebiten.Vertex{
				DstX: x + float32(math.Cos(ang)*rad), DstY: y + float32(math.Sin(ang)*rad),
				SrcX: 0, SrcY: 0, ColorR: r, ColorG: g, ColorB: b, ColorA: a,
			})
		}
		for k := 1; k < polygonVertices-1; k++ {
			indices = append(indices, base, base+uint16(k), base+uint16(k+1))
		}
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
		rock := f.style.rock
		push(x, y, c.size, c.rot, float32(rock.R)/255, float32(rock.G)/255, float32(rock.B)/255, fade)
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
		sparkColor := f.style.spark
		sparkColor.A = uint8(float32(sparkColor.A) * fade)
		vector.StrokeLine(dst, x-dx, y-dy, x, y, 1.15, sparkColor, true)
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
		duration := float32(.9 + .25*float64(f.depletionScale))
		u := float32(f.depletion) / duration
		x, y := mapPoint(f.ringX, f.ringY)
		if u < 1 {
			scale := f.depletionScale
			coronaVertices, coronaIndices := buildDepletionCoronaMesh(x, y, scale, u, uint32(f.pathSeed))
			dst.DrawTriangles(coronaVertices, coronaIndices, whitePixel(), &ebiten.DrawTrianglesOptions{
				Blend:          ebiten.BlendLighter,
				ColorScaleMode: ebiten.ColorScaleModePremultipliedAlpha,
				AntiAlias:      true,
			})
			vector.StrokeCircle(dst, x, y, (10+u*78)*scale, 3.0*(1-u), color.RGBA{R: 90, G: 225, B: 255, A: uint8(170 * (1 - u))}, true)
			delayed := max(float32(0), (u-.16)/.84)
			vector.StrokeCircle(dst, x, y, (8+delayed*112)*scale, 2.2*(1-delayed), color.RGBA{R: 255, G: 143, B: 42, A: uint8(190 * (1 - delayed))}, true)
			drawGlow(dst, x, y, (34+u*72)*scale, 1.0, .34, .06, .24*(1-u))
		}
	}
	if f.intake > 0 {
		drawGlow(dst, shipX, shipY, 26*float32((0.22-f.intake)/0.22)+10, 0.4, 0.95, 1.0, float32(f.intake)*2.2)
	}
}

// buildDepletionCoronaMesh creates an irregular radial flash with no textured
// rectangle, so even a huge asteroid burst has an organic silhouette and
// cannot reveal sprite corners.
func buildDepletionCoronaMesh(x, y, scale, progress float32, seed uint32) ([]ebiten.Vertex, []uint16) {
	const rays = 14
	alpha := max(float32(0), 1-progress)
	if alpha <= 0 {
		return nil, nil
	}
	vertices := make([]ebiten.Vertex, 1, rays+1)
	centerAlpha := alpha * .24
	vertices[0] = ebiten.Vertex{
		DstX: x, DstY: y, ColorR: 1 * centerAlpha, ColorG: .28 * centerAlpha,
		ColorB: .035 * centerAlpha, ColorA: centerAlpha,
	}
	radius := (18 + progress*92) * scale
	for i := 0; i < rays; i++ {
		h := mixHash(seed ^ uint32(i+1)*0x9e3779b9)
		angle := float64(i)*2*math.Pi/rays + float64(int(h%101)-50)/900
		r := radius * (.72 + float32((h/101)%37)/100)
		edgeAlpha := alpha * (.018 + float32((h/71)%5)/100)
		vertices = append(vertices, ebiten.Vertex{
			DstX:   x + float32(math.Cos(angle))*r,
			DstY:   y + float32(math.Sin(angle))*r,
			ColorR: 1 * edgeAlpha, ColorG: .36 * edgeAlpha,
			ColorB: .055 * edgeAlpha, ColorA: edgeAlpha,
		})
	}
	indices := make([]uint16, 0, rays*3)
	for i := 0; i < rays; i++ {
		indices = append(indices, 0, uint16(i+1), uint16((i+1)%rays+1))
	}
	return vertices, indices
}

// buildBeamMesh builds the three-layer laser: wide cyan glow, mid beam, and a
// white-hot core, with energy pulses traveling from the ship into the rock.
func buildBeamMesh(fromX, fromY, toX, toY float32, t, seed, flash float64, alphaScale float32) ([]ebiten.Vertex, []uint16) {
	return buildStyledBeamMesh(fromX, fromY, toX, toY, t, seed, flash, alphaScale, miningVisualStyleFor("safe_belt", "foundation"))
}

func buildStyledBeamMesh(fromX, fromY, toX, toY float32, t, seed, flash float64, alphaScale float32, style miningVisualStyle) ([]ebiten.Vertex, []uint16) {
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
		{10.0, style.beamOuter[0], style.beamOuter[1], style.beamOuter[2], 0.22},
		{4.2, style.beamMid[0], style.beamMid[1], style.beamMid[2], 0.55},
		{1.8, style.beamCore[0], style.beamCore[1], style.beamCore[2], 0.95},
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
