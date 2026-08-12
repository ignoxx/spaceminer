# HTML/CSS UI prototype

This package is an isolated, throwaway experiment that translates authored
HTML and a deliberately bounded CSS subset into an Ebitengine UI. It does not
replace the production client UI and it does not own game state.

Run it from the repository root:

```sh
make run-html-ui
make run-html-ui HTML_UI_ARGS="-variant c -width 1920 -height 1080"
```

The default sources are
[`prototype/expedition.html`](prototype/expedition.html) and
[`prototype/expedition.css`](prototype/expedition.css). Save either file while
the program is running to hot-reload it. A parse failure leaves the previous
valid document on screen.

Controls:

- click the A/B/C bar to switch among three independently authored layouts;
- click buttons, checkboxes, the select, or the range control;
- click and type in chat inputs; Enter submits;
- Tab and Shift+Tab move focus; Enter/Space activates focused controls;
- F2 shows computed layout bounds and F5 forces a reload;
- the Map and Settings buttons demonstrate `data-action` dispatch.

Useful capture flags:

```sh
go run ./cmd/htmluiprototype -variant a -capture artifacts/a.png
go run ./cmd/htmluiprototype -settings -capture artifacts/settings.png
go run ./cmd/htmluiprototype -bounds -capture artifacts/bounds.png
```

## Pipeline

```text
HTML source -> retained DOM -> {{model}} bindings
                              |
CSS source  -> rules/cascade --+-> block/flex/grid layout
                                      |
pointer + keyboard -> pseudo state -> Ebitengine painter
                                      |
                         cached transparent UI layer
                                      |
                           animated game world composite
```

The parser and retained tree are engine-neutral. Layout produces absolute
pixel boxes. The painter is the Ebitengine adapter. `data-action` values are
dispatched to Go; no JavaScript runtime is embedded. A real client would map
those actions to typed presentation intents while continuing to receive game
state through immutable snapshots/messages.

## Supported authoring surface

HTML:

- ordinary semantic/container elements, IDs, classes, attributes, and inline
  `style`;
- `button`, text `input`, checkbox, range, `select`/`option`, `progress`, and
  `meter` behavior;
- `{{name}}` interpolation in text and attributes;
- `data-action` and `data-submit` hooks.

CSS:

- source-order cascade, specificity, `!important`, inherited text properties,
  inline declarations, and custom properties with `var()` fallbacks;
- tag, class, ID, attribute, descendant, and child selectors;
- `:root`, `:hover`, `:active`, `:focus`, `:disabled`, `:checked`,
  `:first-child`, `:last-child`, and integer `:nth-child()`;
- block, row/column flex (grow, shrink, basis, wrap, alignment), a practical
  row-major grid (fixed/percent/fr/repeat tracks and spans), absolute/fixed
  positioning, box model, min/max sizes, aspect ratio, gaps, and overflow;
- px, percent, vw, vh, rem, and em lengths;
- solid/rgba colors, two-stop linear gradients, borders, a left accent border,
  rounded surfaces, shadows, opacity, typography, text transforms, and
  progress/control accents;
- width/height media queries.

Runtime behavior includes hit testing, hover/pressed/focus styles, pointer
capture for ranges, caret navigation/edit/delete, select cycling, checkbox
state, wheel scrolling, focus traversal, resizing, and dirty-layer caching.

## Intentional limits

This is not a browser and unsupported CSS is ignored. In particular it has no
JavaScript, DOM scripting API, floats, tables, full inline formatting context,
sibling selectors, generated content, `calc()`, transforms, transitions,
animations, multi-stop gradients, full grid track sizing, or standards-grade
scrollbars. It has no clipboard integration, IME composition, semantic
accessibility tree, screen-reader bridge, gamepad navigation, localization
layout policy, or production font/complex-script pipeline yet. Select controls
cycle choices instead of opening a platform menu.

The cache is invalidated on style, layout, input-state, model, viewport, and
caret-phase changes. The prototype currently rebuilds the full active UI layer
when dirty; a production version should propagate dirty flags to subtrees and
cache selector candidates/computed styles.

See [`docs/html-css-ui-prototype.md`](../../docs/html-css-ui-prototype.md) for
the research, measured results, ADR conflict, and production recommendation.
