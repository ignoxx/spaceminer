package htmluiprototype

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func authoredSources(b *testing.B) ([]byte, []byte) {
	b.Helper()
	htmlData, err := os.ReadFile(filepath.Join("prototype", "expedition.html"))
	if err != nil {
		b.Fatal(err)
	}
	cssData, err := os.ReadFile(filepath.Join("prototype", "expedition.css"))
	if err != nil {
		b.Fatal(err)
	}
	return htmlData, cssData
}

func TestCSSCascadeAndAbsoluteLayout(t *testing.T) {
	doc, err := ParseHTML(strings.NewReader(`<body><main id="app" class="shell"><button id="action">Mine</button></main></body>`))
	if err != nil {
		t.Fatal(err)
	}
	sheet, err := ParseCSS(strings.NewReader(`
		:root { --accent: #40e0d0; }
		.shell { position: relative; width: 100%; height: 100%; }
		button { position: absolute; left: 20px; right: 30px; bottom: 10px; height: 40px; color: var(--accent); }
		button:hover { color: #ffffff; }
	`))
	if err != nil {
		t.Fatal(err)
	}
	renderer := NewRenderer()
	renderer.ViewportW, renderer.ViewportH = 800, 600
	sheet.Apply(doc, Box{W: 800, H: 600}, PseudoState{})
	layout := LayoutEngine{Viewport: Box{W: 800, H: 600}, Measure: renderer}
	layout.Layout(doc, 800, 600)
	button := doc.ByID["action"]
	if button.Box.X != 20 || button.Box.W != 750 || button.Box.Y != 550 || button.Box.H != 40 {
		t.Fatalf("absolute stretch = %+v", button.Box)
	}
	if button.Style.Color.R != 0x40 || button.Style.Color.G != 0xe0 {
		t.Fatalf("variable color = %#v", button.Style.Color)
	}
	sheet.Apply(doc, Box{W: 800, H: 600}, PseudoState{Hovered: button})
	if button.Style.Color.R != 255 {
		t.Fatalf("hover color = %#v", button.Style.Color)
	}
}

func TestBindingsRefreshTextAndAttributes(t *testing.T) {
	doc, err := ParseHTML(strings.NewReader(`<body><strong id="copy">{{cargo}} CU</strong><progress id="meter" value="{{cargo}}" max="24"></progress></body>`))
	if err != nil {
		t.Fatal(err)
	}
	doc.Bind(map[string]string{"cargo": "8"})
	if got := doc.ByID["meter"].Attr("value"); got != "8" {
		t.Fatalf("first attribute binding = %q", got)
	}
	doc.Bind(map[string]string{"cargo": "19"})
	if got := doc.ByID["meter"].Attr("value"); got != "19" {
		t.Fatalf("refreshed attribute binding = %q", got)
	}
	if got := descendantText(doc.ByID["copy"]); got != "19 CU" {
		t.Fatalf("refreshed text binding = %q", got)
	}
}

func TestHiddenAncestorRemovesDescendantsFromInput(t *testing.T) {
	doc, err := ParseHTML(strings.NewReader(`<body><section id="hidden"><button id="button">Mine</button></section></body>`))
	if err != nil {
		t.Fatal(err)
	}
	hidden, button := doc.ByID["hidden"], doc.ByID["button"]
	hidden.Style.Visibility = true
	hidden.Style.Display = displayNone
	button.Style.Visibility = true
	button.Style.Display = displayFlex
	button.Box = Box{X: 10, Y: 10, W: 100, H: 40}
	if button.Focusable() {
		t.Fatal("button under display:none ancestor is focusable")
	}
	if got := hitTest(doc, 20, 20); got != nil {
		t.Fatalf("hidden descendant was hit: %v", got.ID)
	}
}

func TestChildAndDescendantSelectors(t *testing.T) {
	doc, err := ParseHTML(strings.NewReader(`<body><main class="shell"><section class="direct"><button id="direct"></button></section><div><section class="nested"><button id="nested"></button></section></div></main></body>`))
	if err != nil {
		t.Fatal(err)
	}
	childSelector, err := parseSelector(`.shell > .direct`)
	if err != nil {
		t.Fatal(err)
	}
	if !childSelector.Matches(doc.ByID["direct"].Parent, PseudoState{}) || childSelector.Matches(doc.ByID["nested"].Parent, PseudoState{}) {
		t.Fatal("child combinator matched the wrong depth")
	}
	descendantSelector, err := parseSelector(`.shell button`)
	if err != nil {
		t.Fatal(err)
	}
	if !descendantSelector.Matches(doc.ByID["direct"], PseudoState{}) || !descendantSelector.Matches(doc.ByID["nested"], PseudoState{}) {
		t.Fatal("descendant combinator did not match both buttons")
	}
}

func TestAuthoredPrototypeSwitcherIsVisible(t *testing.T) {
	root := filepath.Join("prototype")
	runtime, err := NewRuntime(filepath.Join(root, "expedition.html"), filepath.Join(root, "expedition.css"), 1920, 1080, map[string]string{"credits": "18,420", "hull": "82", "energy": "61", "radiation": "18", "cargo": "18", "asteroid_hp": "64", "mining_action": "Begin mining", "engine_status": "test"})
	if err != nil {
		t.Fatal(err)
	}
	defer runtime.Close()
	runtime.Document.ByID["app"].RemoveClass("variant-a")
	runtime.Document.ByID["app"].AddClass("variant-c")
	runtime.Refresh()
	node := runtime.Document.ByID["variant-a"]
	if node == nil {
		t.Fatal("variant switcher button not indexed")
	}
	bar := node.Parent
	if bar.Box.Y < 0 || bar.Box.Y+bar.Box.H > 1080 || bar.Box.W <= 0 {
		t.Fatalf("switcher outside viewport: %+v", bar.Box)
	}
	if target := runtime.Document.ByID["field-target"]; target != nil && target.Box.H > 180 {
		t.Fatalf("single-row field target should be compact: %+v", target.Box)
	}
}

func TestGridAutoPlacementRespectsExplicitSpanAndAlignment(t *testing.T) {
	doc, err := ParseHTML(strings.NewReader(`<body><main id="app"><section id="composer"><div id="message">message</div><input id="reply"><button id="send">Send</button></section><section id="center"><button id="centered">Mine</button></section></main></body>`))
	if err != nil {
		t.Fatal(err)
	}
	sheet, err := ParseCSS(strings.NewReader(`
		#app { position: relative; width: 100%; height: 100%; }
		#composer { position: absolute; left: 0; top: 0; width: 400px; height: 87px; display: grid; grid-template-columns: 1fr 72px; grid-template-rows: 38px 42px; gap: 7px; }
		#message { grid-column: 1 / span 2; }
		#center { position: absolute; left: 0; top: 100px; width: 400px; height: 100px; display: grid; grid-template-columns: 1fr; align-items: center; }
		#centered { height: 40px; }
	`))
	if err != nil {
		t.Fatal(err)
	}
	renderer := NewRenderer()
	renderer.ViewportW, renderer.ViewportH = 800, 600
	sheet.Apply(doc, Box{W: 800, H: 600}, PseudoState{})
	layout := LayoutEngine{Viewport: Box{W: 800, H: 600}, Measure: renderer}
	layout.Layout(doc, 800, 600)
	reply, send := doc.ByID["reply"], doc.ByID["send"]
	if reply.Box.Y != 45 || reply.Box.X != 0 || send.Box.Y != 45 || send.Box.X <= reply.Box.X+reply.Box.W {
		t.Fatalf("auto placement did not advance past explicit span: reply=%+v send=%+v", reply.Box, send.Box)
	}
	centered := doc.ByID["centered"]
	if centered.Box.Y != 130 || centered.Box.H != 40 {
		t.Fatalf("grid align-items center = %+v", centered.Box)
	}
}

func TestFlexIntrinsicSizeHonorsDescendantMinimum(t *testing.T) {
	doc, err := ParseHTML(strings.NewReader(`<body><main id="app"><section id="column"><footer id="footer"><button id="button">Apply</button></footer></section></main></body>`))
	if err != nil {
		t.Fatal(err)
	}
	sheet, err := ParseCSS(strings.NewReader(`
		#app { position: relative; width: 100%; height: 100%; }
		#column { position: absolute; left: 0; top: 0; width: 300px; display: flex; flex-direction: column; }
		#footer { display: flex; }
		button { min-height: 40px; }
	`))
	if err != nil {
		t.Fatal(err)
	}
	renderer := NewRenderer()
	renderer.ViewportW, renderer.ViewportH = 800, 600
	sheet.Apply(doc, Box{W: 800, H: 600}, PseudoState{})
	layout := LayoutEngine{Viewport: Box{W: 800, H: 600}, Measure: renderer}
	layout.Layout(doc, 800, 600)
	if got := doc.ByID["footer"].Box.H; got < 40 {
		t.Fatalf("footer collapsed below button minimum: %v", got)
	}
	if got := doc.ByID["button"].Box.H; got < 40 {
		t.Fatalf("button collapsed below minimum: %v", got)
	}
}

func TestReloadKeepsLastValidDocument(t *testing.T) {
	directory := t.TempDir()
	htmlPath, cssPath := filepath.Join(directory, "ui.html"), filepath.Join(directory, "ui.css")
	if err := os.WriteFile(htmlPath, []byte(`<body><main id="app">ready</main></body>`), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(cssPath, []byte(`#app { color: #abcdef; }`), 0o600); err != nil {
		t.Fatal(err)
	}
	runtime, err := NewRuntime(htmlPath, cssPath, 800, 600, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer runtime.Close()
	validDocument := runtime.Document
	if err := os.WriteFile(cssPath, []byte(`}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := runtime.Reload(); err == nil {
		t.Fatal("malformed CSS reload unexpectedly succeeded")
	}
	if runtime.Document != validDocument {
		t.Fatal("failed reload replaced the last valid document")
	}
}

func BenchmarkAuthoredParse(b *testing.B) {
	htmlData, cssData := authoredSources(b)
	b.ReportAllocs()
	b.ResetTimer()
	for range b.N {
		if _, err := ParseHTML(strings.NewReader(string(htmlData))); err != nil {
			b.Fatal(err)
		}
		if _, err := ParseCSS(strings.NewReader(string(cssData))); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkAuthoredReflow1920x1080(b *testing.B) {
	htmlData, cssData := authoredSources(b)
	doc, err := ParseHTML(strings.NewReader(string(htmlData)))
	if err != nil {
		b.Fatal(err)
	}
	sheet, err := ParseCSS(strings.NewReader(string(cssData)))
	if err != nil {
		b.Fatal(err)
	}
	renderer := NewRenderer()
	renderer.ViewportW, renderer.ViewportH = 1920, 1080
	layout := LayoutEngine{Viewport: Box{W: 1920, H: 1080}, Measure: renderer}
	b.ReportAllocs()
	b.ReportMetric(float64(len(doc.Nodes)), "nodes")
	b.ReportMetric(float64(len(sheet.Rules)), "rules")
	b.ResetTimer()
	for range b.N {
		sheet.Apply(doc, Box{W: 1920, H: 1080}, PseudoState{})
		layout.Layout(doc, 1920, 1080)
	}
}
