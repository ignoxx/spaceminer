package ebitenapp

import (
	"bytes"
	"fmt"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"log/slog"
	"math"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/audio"
	"github.com/hajimehoshi/ebiten/v2/audio/vorbis"
	text "github.com/hajimehoshi/ebiten/v2/text/v2"
	"golang.org/x/image/font/gofont/goregular"

	"github.com/ignoxx/spaceminer/internal/assets"
)

const (
	showcaseSampleRate = 48000
	UIFontAssetPath    = "fonts/InterVariable.ttf"
	baseUIFontSize     = 14
)

var activeFontRuntime = newFontRuntime("")

type imageResource struct {
	cache *assets.CachedFile[image.Image]
	image *ebiten.Image
}

type shaderResource struct {
	cache  *assets.CachedFile[*ebiten.Shader]
	shader *ebiten.Shader
}

type fontFaceKey struct {
	size     int
	weight   int
	fallback bool
}

type fontRuntime struct {
	cache          *assets.CachedFile[*text.GoTextFaceSource]
	fallbackSource *text.GoTextFaceSource
	faces          map[fontFaceKey]text.Face
	report         func(string, error)
	id             uint64
	generation     uint64
}

var nextFontRuntimeID uint64

func newFontRuntime(root string) *fontRuntime {
	fallback, err := text.NewGoTextFaceSource(bytes.NewReader(goregular.TTF))
	if err != nil {
		panic(fmt.Sprintf("parse built-in UI font fallback: %v", err))
	}
	nextFontRuntimeID++
	return &fontRuntime{
		cache:          assets.NewCachedFile[*text.GoTextFaceSource](root, UIFontAssetPath),
		fallbackSource: fallback,
		faces:          make(map[fontFaceKey]text.Face),
		id:             nextFontRuntimeID,
	}
}

// loadSource resolves the loose UI font asset (or the built-in fallback) and
// bumps the generation whenever the asset file changes so cached high-res text
// sprites can be invalidated on hot reload.
func (r *fontRuntime) loadSource() (source *text.GoTextFaceSource, fallback bool) {
	source, changed, err := r.cache.Load(func(data []byte) (*text.GoTextFaceSource, error) {
		return text.NewGoTextFaceSource(bytes.NewReader(data))
	})
	if r.report != nil {
		r.report(UIFontAssetPath, err)
	}
	if changed {
		clear(r.faces)
		r.generation++
	}
	if source == nil {
		return r.fallbackSource, true
	}
	return source, false
}

func (r *fontRuntime) face(scale float64) text.Face {
	return r.faceAt(r.faceSize(scale))
}

// faceSize returns the on-screen font size (in pixels) that a given scale
// renders at, preserving the readability floor used across the UI.
func (r *fontRuntime) faceSize(scale float64) int {
	return max(10, int(math.Round(baseUIFontSize*scale)))
}

// faceAt returns a face at an explicit size in pixels.
func (r *fontRuntime) faceAt(size int) text.Face {
	return r.faceAtWeight(size, 450)
}

// faceAtWeight exposes the same Inter variable-font weights used by the
// component gallery.  The built-in recovery face is intentionally left at its
// native weight because it has no variable-font axis.
func (r *fontRuntime) faceAtWeight(size, weight int) text.Face {
	source, fallback := r.loadSource()
	key := fontFaceKey{size: size, weight: weight, fallback: fallback}
	if face := r.faces[key]; face != nil {
		return face
	}
	face := &text.GoTextFace{Source: source, Size: float64(size)}
	if !fallback {
		face.SetVariation(text.MustParseTag("wght"), float32(weight))
	}
	r.faces[key] = face
	return face
}

type assetRuntime struct {
	root             string
	images           map[string]*imageResource
	shaders          map[string]*shaderResource
	audio            map[assets.Cue]*assets.CachedFile[io.ReadSeeker]
	ambients         map[assets.Ambient]*assets.CachedFile[io.ReadSeeker]
	fonts            *fontRuntime
	context          *audio.Context
	cuePlayers       map[assets.Cue]*audio.Player
	ambientPlayer    *audio.Player
	ambient          assets.Ambient
	reported         map[string]string
	rotatingSprites  map[string]*rotatingSprite
	asteroidUniforms map[asteroidUniformKey]map[string]any
	asteroidSurfaces map[asteroidSurfaceKey]*ebiten.Image
	shipSurfaces     map[shipSurfaceKey]*ebiten.Image
}

func newAssetRuntime(root string) *assetRuntime {
	r := &assetRuntime{
		root: root, images: map[string]*imageResource{}, shaders: map[string]*shaderResource{},
		audio: map[assets.Cue]*assets.CachedFile[io.ReadSeeker]{}, ambients: map[assets.Ambient]*assets.CachedFile[io.ReadSeeker]{}, cuePlayers: map[assets.Cue]*audio.Player{}, reported: map[string]string{},
		rotatingSprites:  map[string]*rotatingSprite{},
		asteroidUniforms: map[asteroidUniformKey]map[string]any{},
		asteroidSurfaces: map[asteroidSurfaceKey]*ebiten.Image{},
		shipSurfaces:     map[shipSurfaceKey]*ebiten.Image{},
	}
	r.fonts = newFontRuntime(root)
	r.fonts.report = r.report
	return r
}

// newConnectedAssetRuntime is the wiring seam that keeps the production
// renderer on the exact loose asset root selected and validated by cmd/client.
func newConnectedAssetRuntime(root string) *assetRuntime { return newAssetRuntime(root) }

func (r *assetRuntime) report(key string, err error) {
	if err == nil {
		delete(r.reported, key)
		return
	}
	if r.reported[key] == err.Error() {
		return
	}
	r.reported[key] = err.Error()
	slog.Warn("presentation asset unavailable", "asset", key, "err", err)
}

func (r *assetRuntime) image(logicalPath string) *ebiten.Image {
	if logicalPath == "" {
		return nil
	}
	resource := r.images[logicalPath]
	if resource == nil {
		resource = &imageResource{cache: assets.NewCachedFile[image.Image](r.root, logicalPath)}
		r.images[logicalPath] = resource
	}
	decoded, changed, err := resource.cache.Load(func(data []byte) (image.Image, error) {
		value, _, decodeErr := image.Decode(bytes.NewReader(data))
		return value, decodeErr
	})
	r.report(logicalPath, err)
	if changed {
		resource.image = ebiten.NewImageFromImage(decoded)
	}
	return resource.image
}

func (r *assetRuntime) rotatingSprite(logicalPath string) *rotatingSprite {
	if logicalPath == "" {
		return nil
	}
	if sprite, ok := r.rotatingSprites[logicalPath]; ok {
		return sprite
	}
	img := r.image(logicalPath)
	if img == nil {
		return nil
	}
	sprite := newRotatingSprite(img)
	r.rotatingSprites[logicalPath] = sprite
	return sprite
}

func (r *assetRuntime) shader(logicalPath string) *ebiten.Shader {
	if logicalPath == "" {
		return nil
	}
	resource := r.shaders[logicalPath]
	if resource == nil {
		resource = &shaderResource{cache: assets.NewCachedFile[*ebiten.Shader](r.root, logicalPath)}
		r.shaders[logicalPath] = resource
	}
	shader, changed, err := resource.cache.Load(ebiten.NewShader)
	r.report(logicalPath, err)
	if changed {
		resource.shader = shader
	}
	return resource.shader
}

func (r *assetRuntime) play(cue assets.Cue, volume float64) {
	logicalPath, ok := assets.CuePath(cue)
	if !ok {
		r.report(string(cue), fmt.Errorf("unknown audio cue"))
		return
	}
	cache := r.audio[cue]
	if cache == nil {
		cache = assets.NewCachedFile[io.ReadSeeker](r.root, logicalPath)
		r.audio[cue] = cache
	}
	stream, _, err := cache.Load(func(data []byte) (io.ReadSeeker, error) {
		return vorbis.DecodeWithSampleRate(showcaseSampleRate, bytes.NewReader(data))
	})
	r.report(logicalPath, err)
	if err != nil || stream == nil {
		return
	}
	if player := r.cuePlayers[cue]; player != nil && player.IsPlaying() {
		player.SetVolume(max(0, min(1, volume)))
		return
	}
	if r.context == nil {
		r.context = audio.NewContext(showcaseSampleRate)
	}
	if player := r.cuePlayers[cue]; player != nil {
		_ = player.Close()
	}
	_, _ = stream.Seek(0, io.SeekStart)
	player, playerErr := audio.NewPlayer(r.context, stream)
	if playerErr != nil {
		r.report(logicalPath, playerErr)
		return
	}
	player.SetVolume(max(0, min(1, volume)))
	r.cuePlayers[cue] = player
	player.Play()
}

func (r *assetRuntime) updateAmbient(kind assets.Ambient, volume float64) {
	volume = max(0, min(1, volume))
	if kind == r.ambient && r.ambientPlayer != nil {
		r.ambientPlayer.SetVolume(volume)
		if !r.ambientPlayer.IsPlaying() {
			if err := r.ambientPlayer.Rewind(); err != nil {
				r.report("ambient:"+string(kind), err)
				return
			}
			r.ambientPlayer.Play()
		}
		return
	}
	if r.ambientPlayer != nil {
		_ = r.ambientPlayer.Close()
		r.ambientPlayer = nil
	}
	r.ambient = kind
	if kind == "" {
		return
	}
	logicalPath, ok := assets.AmbientPath(kind)
	if !ok {
		r.report("ambient:"+string(kind), fmt.Errorf("unknown ambient context"))
		return
	}
	cache := r.ambients[kind]
	if cache == nil {
		cache = assets.NewCachedFile[io.ReadSeeker](r.root, logicalPath)
		r.ambients[kind] = cache
	}
	stream, _, err := cache.Load(func(data []byte) (io.ReadSeeker, error) {
		return vorbis.DecodeWithSampleRate(showcaseSampleRate, bytes.NewReader(data))
	})
	r.report(logicalPath, err)
	if err != nil || stream == nil {
		return
	}
	if r.context == nil {
		r.context = audio.NewContext(showcaseSampleRate)
	}
	_, _ = stream.Seek(0, io.SeekStart)
	player, playerErr := audio.NewPlayer(r.context, stream)
	if playerErr != nil {
		r.report(logicalPath, playerErr)
		return
	}
	player.SetVolume(volume)
	r.ambientPlayer = player
	player.Play()
}

func (r *assetRuntime) close() {
	for cue, player := range r.cuePlayers {
		_ = player.Close()
		delete(r.cuePlayers, cue)
	}
	if r.ambientPlayer != nil {
		_ = r.ambientPlayer.Close()
		r.ambientPlayer = nil
	}
	r.ambient = ""
}

func (r *assetRuntime) status() string {
	if len(r.reported) == 0 {
		return "ASSETS VALID · LIVE RELOAD READY"
	}
	return fmt.Sprintf("%d MISSING/INVALID · PREVIOUS VALID KEPT", len(r.reported))
}
