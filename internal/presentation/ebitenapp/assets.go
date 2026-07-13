package ebitenapp

import (
	"bytes"
	"fmt"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"log/slog"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/audio"
	"github.com/hajimehoshi/ebiten/v2/audio/vorbis"

	"github.com/ignoxx/spaceminer/internal/assets"
)

const showcaseSampleRate = 48000

type imageResource struct {
	cache *assets.CachedFile[image.Image]
	image *ebiten.Image
}

type shaderResource struct {
	cache  *assets.CachedFile[*ebiten.Shader]
	shader *ebiten.Shader
}

type assetRuntime struct {
	root     string
	images   map[string]*imageResource
	shaders  map[string]*shaderResource
	audio    map[assets.Cue]*assets.CachedFile[io.ReadSeeker]
	context  *audio.Context
	player   *audio.Player
	reported map[string]string
}

func newAssetRuntime(root string) *assetRuntime {
	return &assetRuntime{root: root, images: map[string]*imageResource{}, shaders: map[string]*shaderResource{}, audio: map[assets.Cue]*assets.CachedFile[io.ReadSeeker]{}, reported: map[string]string{}}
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
	if r.context == nil {
		r.context = audio.NewContext(showcaseSampleRate)
	}
	if r.player != nil {
		r.player.Close()
	}
	_, _ = stream.Seek(0, io.SeekStart)
	player, playerErr := audio.NewPlayer(r.context, stream)
	if playerErr != nil {
		r.report(logicalPath, playerErr)
		return
	}
	player.SetVolume(max(0, min(1, volume)))
	r.player = player
	r.player.Play()
}

func (r *assetRuntime) status() string {
	if len(r.reported) == 0 {
		return "ASSETS VALID · LIVE RELOAD READY"
	}
	return fmt.Sprintf("%d MISSING/INVALID · PREVIOUS VALID KEPT", len(r.reported))
}
