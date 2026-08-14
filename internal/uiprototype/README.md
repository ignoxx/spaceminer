# Spaceminer UI prototype

Offline presentation laboratory for Spaceminer's reusable UI components and
complete deterministic screen states. It runs without the server, connected
client, or authoritative gameplay logic.

Run from the repository root:

```sh
go run ./cmd/uiprototype
```

The executable opens the expedition screen with prototype-only scenario
switching. Open a clean deterministic state or return to the component gallery:

```sh
go run ./cmd/uiprototype -view expedition -scenario mining -clean
go run ./cmd/uiprototype -view gallery -category 6
```

Captures can open directly at a representative state, for example:

```sh
go run ./cmd/uiprototype -width 2560 -height 1440 -view expedition -scenario danger -clean
go run ./cmd/uiprototype -width 1920 -height 1080 -view expedition -scenario mining -ui-scale 1.25 -text-scale 1.2 -clean
go run ./cmd/uiprototype -width 1920 -height 1080 -view expedition -overlay settings -clean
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

## Expedition screen

The first complete screen is intentionally sparse:

- Energy and cargo remain in a stable bottom-center flight dock.
- Healthy hull and safe radiation stay hidden until they need attention.
- Selecting an asteroid reveals its target marker and one contextual
  Mine/Stop action beside the world object.
- Station return/entry, destination cancellation, chat, map, settings, and the
  optional legacy minimap all have direct mouse paths.
- UI scale and text size are independent mouse-operable settings; expedition
  composition stays edge-anchored from 80–125% UI and 80–140% text.
- Credits and detailed statistics are deferred to Station views because they
  do not help the player make an expedition decision.

Pointer ownership is decided where the mouse press begins. A press on painted
UI or a world entity never moves the ship; a press beginning in empty world
continues steering across the HUD until release. The offline state model keeps
mining intent separate from active mining so range loss can pause and resume
the presentation without inventing gameplay results.

Current deliberate limitations:

- The Destinations overlay only provides the required mouse route to Station.
  It does not pretend to be the exploration map; fog of war, discovered
  biomes, saved destinations, and personal markers will be designed together
  as their own focused screen.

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
