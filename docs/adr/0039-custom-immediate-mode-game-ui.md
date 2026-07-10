# Custom immediate-mode game UI

The MVP client uses a small custom immediate-mode UI layer over Ebitengine rather than a retained widget framework or a generic debug-style ImGui interface. Each frame draws panels, controls, bars, and text from current game/UI state; only genuinely persistent interaction state, such as focus, typed chat text, panel visibility, and scroll position, is retained in a small UI-state object.

This matches the limited MVP interface, stays usable in the offline showcase, and lets presentation work change styling and composition without a deep widget hierarchy. Layout uses a 2560×1440 reference canvas, scales from the actual window and a user UI-scale setting, and anchors panels to screen edges rather than stretching them on wider displays. A full visual UI editor, general-purpose layout system, and hot reload of UI code remain out of scope.
