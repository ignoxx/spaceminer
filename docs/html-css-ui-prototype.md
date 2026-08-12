# HTML/CSS-to-Ebitengine UI prototype report

## Question and result

Can web-style authoring give an agent enough leverage to design a game UI while
the shipped client remains Go/Ebitengine?

Yes, with an important boundary: a focused HTML/CSS dialect is practical and
useful; attempting to reproduce a browser is not. This prototype renders real
HTML and CSS into Ebitengine, supports the layout and control behaviors needed
by the expedition HUD, hot-reloads authoring sources, and produced three
visually distinct 1920x1080 interfaces without translating each design into
hand-positioned Go.

The prototype is intentionally retained mode. HUD structure is mostly stable,
CSS pseudo-state and forms are naturally stateful, and retained nodes make it
possible to reflow only on changes and cache the resulting transparent UI
layer. The animated game world is still immediate Ebitengine rendering.

This is evidence for a hybrid production direction, not a recommendation to
merge the package into the client unchanged.

## Research and selection

| Candidate | What it offers | Prototype decision |
| --- | --- | --- |
| EbitenUI | Retained widgets and layouts directly on Ebitengine | Strong production fallback, but its authoring model is Go/widget configuration rather than HTML/CSS. It does not answer the design-leverage question by itself. |
| Cogent Core | Broad CSS-inspired styling, rich widgets, and a mature retained scene | Useful reference, but it is a separate application/rendering framework rather than a small Ebitengine UI adapter. |
| Yoga / Go flex ports | Mature or compact flexbox calculation | Flex alone does not provide cascade, grid, controls, bindings, input, or Ebitengine painting. C/C++ Yoga also increases cross-build complexity. |
| `github.com/SCKelemen/layout` | Modern Go flex/grid layout experiment | The newer Go requirement is acceptable for this repository. It was not selected because the inspected module was still an early integration bet and did not include a clear license file; those concerns outweigh toolchain version. |
| Browser/webview overlay | Real HTML/CSS implementation | Wrong fit for a portable game render loop, compositing, input ownership, Web builds, and deterministic showcase captures. |
| Bounded custom runtime | Exact authoring surface and direct Ebitengine output | Selected for maximum learning. It combines maintained syntax parsers with a small cascade, layout, interaction, and painter implementation. |

The implementation uses `golang.org/x/net/html` for HTML5 parsing and
`github.com/tdewolff/parse/v2/css` for CSS tokenization. Parsing CSS syntax is
delegated; layout semantics and rendering remain deliberately visible and
testable in this repository.

The permitted Go toolchain upgrade was explicitly not treated as a blocker.
The prototype still targets the repository's current Go version because the
chosen dependencies do not require an upgrade.

## Architecture

The package boundaries are small on purpose:

- `document.go`: retained HTML tree, indexes, classes/attributes, and
  repeatable model interpolation;
- `css.go`: parser adapter, selectors, cascade, variables, media queries, and
  computed styles;
- `layout.go`: block, flex, grid, positioned layout, intrinsic measurement, and
  scrolling geometry;
- `interaction.go`: hit testing, focus, keyboard/pointer controls, form state,
  and action dispatch;
- `render.go`: shared Ebitengine primitives for surfaces, type, inputs,
  progress, checkbox, range, and select controls;
- `runtime.go`: hot reload, dirty/reflow lifecycle, and cached UI compositing;
- `app.go`: deterministic offline space fixture and prototype action model.

All visible instances of a control use the same renderer primitive. The three
screens differ only in HTML structure and CSS. Gameplay simulation does not
enter the DOM: the test app binds a presentation map, and actions return to Go.

The production-friendly split would be:

```text
actor-owned game state -> immutable client view model -> UI bindings
                                                     -> typed UI intent
HTML/CSS assets -> validated/compiled UI document -----------------^
```

## Performance evidence

Measured on the available four-core Skylake-class Linux runner at 1920x1080:

| Work | Result | Notes |
| --- | ---: | --- |
| Parse the 512-node HTML + 199-rule CSS document | ~4.1–6.3 ms | Development reload path, repeated 100-iteration runs |
| Cascade + layout active screen | ~5.0–6.3 ms | Repeated 100-iteration runs; hidden variant/modal subtrees are deferred |
| Allocations per active reflow | ~296 KB / 3,773 allocs | Acceptable for a prototype; production should cache selector candidates/styles |
| Cached UI composite | ~9–29 ms | Headless Xvfb software rasterizer at 1920x1080; this is a full-screen image copy with no GPU acceleration |
| Dirty UI cache rebuild | ~98–133 ms | Headless software vector/text rasterization, not a per-frame cost |

Commands:

```sh
xvfb-run -a go test -run '^$' -bench '^BenchmarkAuthored' -benchtime=100x -benchmem ./internal/htmluiprototype
go run ./cmd/htmluiprototype -width 1920 -height 1080 -capture /tmp/ui.png
```

The headless renderer reports DRI3/EGL unavailable and uses software. The
composite and cache-build figures therefore must not be presented as GPU frame
times. What is established is that parsing/reflow is off the steady-state hot
path, active-screen reflow fits within one 60 Hz frame on this CPU, and an
unchanged UI is one cached transparent-layer draw. Production adoption still
requires timing on the supported GPU/Web targets.

## Design test

The authored specimen deliberately explores three compositions instead of
three skins:

- **A — Edge instruments:** quiet floating islands, maximum world visibility,
  persistent global chat and a direct mining decision;
- **B — Command deck:** a stronger navigation rail and dense bottom operations
  dock for players who prefer scan-friendly telemetry;
- **C — Field notes:** an asymmetric editorial layout with compact tools,
  journal entries, and a tactile central target card.

All three retain the GDC's world-first center, persistent social presence,
one-click primary actions, and visible ship/target state. A shared settings
modal demonstrates text, select, range, checkbox, focus, and button specimens.

Accepted captures are in [`artifacts/html-css-ui-prototype`](../artifacts/html-css-ui-prototype).

## Repository decision conflict

ADR 0039 currently selects a small custom immediate-mode UI and explicitly
keeps a general layout system outside MVP scope. ADR 0011 defers UI layout hot
reload. This prototype intentionally tests the opposite direction on an
isolated branch; it must not silently change either decision.

Adopting the approach requires a superseding ADR that justifies retained UI,
defines the supported dialect, decides whether release builds parse or consume
compiled assets, and updates hot-reload scope. Until then, this package remains
an offline experiment.

## Recommendation

Keep the authoring model, but productionize it as a compiler-backed Ebitengine
UI layer rather than a mini browser:

1. Freeze a versioned, documented dialect from actual game screens. Reject or
   warn on unsupported declarations instead of silently expanding scope.
2. Hot-reload HTML/CSS in the showcase/development client; validate and compile
   them to an immutable typed UI asset for release startup.
3. Preserve the retained tree and cached Ebitengine painter. Add subtree dirty
   propagation, indexed selector matching, render batches/atlases, and GPU/Web
   profiles before setting budgets.
4. Replace stringly `data-action` handling at the game boundary with generated
   or registered typed intents. UI bindings consume immutable presentation
   snapshots and never mutate actor-owned gameplay state.
5. Complete production input: clipboard, IME, text selection painting,
   gamepad/spatial navigation, accessibility metadata, localization, font
   fallback/shaping, and modal focus trapping.
6. Add screenshot/golden tests at supported reference sizes plus layout
   conformance tests for every accepted CSS feature.

If the team does not want to supersede ADR 0039, the useful pieces are still
portable: keep the HTML/CSS tool as a design laboratory or compiler that emits
the existing immediate-mode layout/spec data. That retains agent-friendly
authoring without shipping the runtime.
