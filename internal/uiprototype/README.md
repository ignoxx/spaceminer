# Spaceminer UI prototype

Throwaway question: which component hierarchy and visual language should the
offline Spaceminer interface use before complete screens are composed?

Run from the repository root:

```sh
go run ./cmd/uiprototype
```

Captures can open directly at a representative state, for example:

```sh
go run ./cmd/uiprototype -width 2560 -height 1440 -category 3 -preset 3
```

This package owns its components and deterministic presentation state. It must
not import the connected client, server simulation, or production UI package.

## Styling architecture

`theme.go` is the visual-language entry point. The current package-level
`Theme` preset owns semantic colour, typography, shape, motion, effect,
spacing, and component metrics. Reusable controls draw through shared surface,
type-role, icon, and interaction primitives rather than baking those choices
into gallery cases.

The initial theme is **quiet cockpit glass**: dark blue-black layered surfaces,
restrained cyan focus light, soft depth, and rounded geometry. Cyan communicates
interaction or live state; warning and danger colours are reserved for actual
risk.

The current foundation includes:

- bundled Inter Regular-to-Semibold variable weights and named type roles;
- physical-pixel HiDPI rendering with logical layout coordinates;
- shared Kage-rendered glass surfaces and a restrained cached shader backdrop;
- semantic control states and variants with deterministic presentation-only
  hover, press, focus, and toggle easing;
- one normalized vector icon registry used by every shared control;
- shared buttons, selections, value controls, meters, tabs, navigation actions,
  popovers, confirmation modals, and notification toasts; and
- a browser-owned text editor bridge for native selection, keyboard editing,
  and the real operating-system clipboard in WASM.

Current deliberate limitations:

- True backdrop blur requires a separate world/backdrop image and a multi-pass
  blur composite. The gallery currently validates glass tint, rims, shadows,
  and contrast without pretending that its flat backdrop is blurred.
- Layout remains immediate and reference-canvas based. Shared controls are
  tokenized, while each gallery specimen still owns its composition.
- Theme and typography are initialized package-wide. This is intentionally
  simple for compile-time visual iteration; runtime theme switching would need
  an App-owned theme and a typography cache rebuilt for that theme.
- The `typeMono` role currently reuses weighted Inter. It is a compact numeric
  emphasis role, not a true monospaced font family yet.
- Icons are preprocessed code-native vector paths. Their size, stroke, state,
  and colour are themeable; changing a silhouette means changing the registry
  asset rather than parsing SVG during a frame.
- The tiny animation cache retains presentation interpolation only. It never
  owns fake player data or authoritative gameplay state.
- Shadows and glows are small multi-draw approximations, and surface shader
  uniforms are assembled per draw. They are suitable for this gallery but need
  profiling against full game-screen control counts before broad use.
