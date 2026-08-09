package assets

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"github.com/hajimehoshi/ebiten/v2/audio/vorbis"
)

func TestBundledAudioDecodesAtRuntimeSampleRate(t *testing.T) {
	root := filepath.Join("..", "..", "assets")
	paths := make([]string, 0, len(Cues())+len(Ambients()))
	for _, cue := range Cues() {
		path, _ := CuePath(cue)
		paths = append(paths, path)
	}
	for _, ambient := range Ambients() {
		path, _ := AmbientPath(ambient)
		paths = append(paths, path)
	}
	for _, logicalPath := range paths {
		data, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(logicalPath)))
		if err != nil {
			t.Fatalf("read %s: %v", logicalPath, err)
		}
		stream, err := vorbis.DecodeWithSampleRate(48000, bytes.NewReader(data))
		if err != nil {
			t.Fatalf("decode %s: %v", logicalPath, err)
		}
		if stream == nil {
			t.Fatalf("decode %s returned nil stream", logicalPath)
		}
	}
}
