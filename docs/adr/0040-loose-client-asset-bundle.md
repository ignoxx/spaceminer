# Loose client asset bundle

Client images, shaders, fonts, and audio ship in an `assets/` directory beside the executable rather than being embedded in the Go binary. Development and release use the same logical asset layout, allowing image/shader hot reload during development and ordinary Steam asset patches in release.

The client resolves missing assets to an explicit placeholder and validation reports them before release. Local asset changes are presentation-only: the authoritative server never accepts client-supplied gameplay content or state.
