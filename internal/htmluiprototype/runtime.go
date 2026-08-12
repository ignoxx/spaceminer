package htmluiprototype

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/fsnotify/fsnotify"
	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/inpututil"
)

type ReloadWatcher struct {
	watcher *fsnotify.Watcher
	events  chan struct{}
}

func NewReloadWatcher(paths ...string) (*ReloadWatcher, error) {
	watcher, err := fsnotify.NewWatcher()
	if err != nil {
		return nil, err
	}
	result := &ReloadWatcher{watcher: watcher, events: make(chan struct{}, 1)}
	seen := map[string]bool{}
	for _, path := range paths {
		directory := filepath.Dir(path)
		if seen[directory] {
			continue
		}
		if err := watcher.Add(directory); err != nil {
			watcher.Close()
			return nil, err
		}
		seen[directory] = true
	}
	go func() {
		for {
			select {
			case event, ok := <-watcher.Events:
				if !ok {
					return
				}
				if event.Op&(fsnotify.Write|fsnotify.Create|fsnotify.Rename) != 0 {
					select {
					case result.events <- struct{}{}:
					default:
					}
				}
			case _, ok := <-watcher.Errors:
				if !ok {
					return
				}
			}
		}
	}()
	return result, nil
}

func (w *ReloadWatcher) Changed() bool {
	if w == nil {
		return false
	}
	select {
	case <-w.events:
		return true
	default:
		return false
	}
}
func (w *ReloadWatcher) Close() error {
	if w == nil || w.watcher == nil {
		return nil
	}
	return w.watcher.Close()
}

type Runtime struct {
	HTMLPath, CSSPath  string
	Document           *Document
	Styles             *Stylesheet
	Renderer           *Renderer
	LayoutEngine       *LayoutEngine
	Interaction        *Interaction
	Watcher            *ReloadWatcher
	Model              map[string]string
	Width, Height      int
	LastError          error
	LastReload         time.Time
	LayoutDuration     time.Duration
	PaintDuration      time.Duration
	CacheBuildDuration time.Duration
	ReloadDuration     time.Duration
	ReloadCount        int
	DebugBounds        bool
	OnAction           func(string, *Node)
	lastPseudo         PseudoState
	cache              *ebiten.Image
	dirty              bool
	lastCaretPhase     int64
}

func NewRuntime(htmlPath, cssPath string, width, height int, model map[string]string) (*Runtime, error) {
	renderer := NewRenderer()
	runtime := &Runtime{HTMLPath: htmlPath, CSSPath: cssPath, Width: width, Height: height, Renderer: renderer, LayoutEngine: &LayoutEngine{Measure: renderer}, Model: model}
	runtime.Interaction = NewInteraction(renderer)
	if err := runtime.Reload(); err != nil {
		return nil, err
	}
	watcher, err := NewReloadWatcher(htmlPath, cssPath)
	if err == nil {
		runtime.Watcher = watcher
	}
	return runtime, nil
}

func (r *Runtime) Close() error {
	if r.cache != nil {
		r.cache.Deallocate()
	}
	return r.Watcher.Close()
}

func (r *Runtime) Reload() error {
	started := time.Now()
	htmlData, err := os.ReadFile(r.HTMLPath)
	if err != nil {
		return fmt.Errorf("read %s: %w", r.HTMLPath, err)
	}
	cssData, err := os.ReadFile(r.CSSPath)
	if err != nil {
		return fmt.Errorf("read %s: %w", r.CSSPath, err)
	}
	doc, err := ParseHTML(strings.NewReader(string(htmlData)))
	if err != nil {
		return err
	}
	styles, err := ParseCSS(strings.NewReader(string(cssData)))
	if err != nil {
		return err
	}
	doc.HTMLSrc = string(htmlData)
	doc.Bind(r.Model)
	previousFocus := ""
	if r.Interaction.Focused != nil {
		previousFocus = r.Interaction.Focused.ID
	}
	r.Document, r.Styles = doc, styles
	if previousFocus != "" {
		r.Interaction.setFocus(doc.ByID[previousFocus])
	}
	r.ReloadDuration, r.LastReload, r.LastError = time.Since(started), time.Now(), nil
	r.ReloadCount++
	r.reflow()
	return nil
}

func (r *Runtime) Update() error {
	if r.Watcher != nil && r.Watcher.Changed() {
		if err := r.Reload(); err != nil {
			r.LastError = err
		}
	}
	if inpututil.IsKeyJustPressed(ebiten.KeyF5) {
		if err := r.Reload(); err != nil {
			r.LastError = err
		}
	}
	if inpututil.IsKeyJustPressed(ebiten.KeyF2) {
		r.DebugBounds = !r.DebugBounds
		r.dirty = true
	}
	changed := r.Interaction.Update(r.Document, r.dispatch)
	pseudo := r.Interaction.PseudoState()
	if changed || pseudo != r.lastPseudo {
		r.reflow()
		r.lastPseudo = pseudo
	}
	if r.Interaction.Focused != nil {
		phase := time.Now().UnixMilli() / 530
		if phase != r.lastCaretPhase {
			r.lastCaretPhase = phase
			r.dirty = true
		}
	}
	return nil
}

func (r *Runtime) SetSize(width, height int) {
	if width == r.Width && height == r.Height {
		return
	}
	r.Width, r.Height = width, height
	r.reflow()
}
func (r *Runtime) SetModel(key, value string) {
	r.Model[key] = value
	r.Document.Bind(r.Model)
	r.reflow()
}

func (r *Runtime) Refresh() { r.reflow() }

func (r *Runtime) reflow() {
	started := time.Now()
	r.Renderer.ViewportW, r.Renderer.ViewportH = float32(r.Width), float32(r.Height)
	r.Styles.Apply(r.Document, Box{W: float32(r.Width), H: float32(r.Height)}, r.Interaction.PseudoState())
	r.LayoutEngine.Viewport = Box{W: float32(r.Width), H: float32(r.Height)}
	r.LayoutEngine.Layout(r.Document, float32(r.Width), float32(r.Height))
	r.LayoutDuration = time.Since(started)
	r.dirty = true
}

func (r *Runtime) Draw(screen *ebiten.Image) {
	started := time.Now()
	if r.cache == nil || r.cache.Bounds().Dx() != r.Width || r.cache.Bounds().Dy() != r.Height {
		if r.cache != nil {
			r.cache.Deallocate()
		}
		r.cache = ebiten.NewImage(r.Width, r.Height)
		r.dirty = true
	}
	if r.dirty {
		cacheStarted := time.Now()
		r.cache.Clear()
		r.Renderer.DebugBounds = r.DebugBounds
		r.Renderer.Paint(r.cache, r.Document, time.Now())
		r.CacheBuildDuration = time.Since(cacheStarted)
		r.dirty = false
	}
	screen.DrawImage(r.cache, nil)
	r.PaintDuration = time.Since(started)
}

func (r *Runtime) dispatch(action string, node *Node) {
	if r.OnAction != nil {
		r.OnAction(action, node)
	}
}

func (r *Runtime) FocusedID() string {
	if r.Interaction.Focused == nil {
		return ""
	}
	return r.Interaction.Focused.ID
}
func (r *Runtime) HoveredID() string {
	if r.Interaction.Hovered == nil {
		return ""
	}
	return r.Interaction.Hovered.ID
}
