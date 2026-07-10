# Ebitengine client with an offline presentation sandbox

The MVP client uses Ebitengine because it supports the required Windows/Linux/Web targets, custom Kage shaders, and offscreen image passes suitable for bloom, compositing, trails, asteroid crack layers, and UI effects. The client presentation layer must also include a standalone local showcase mode that runs without a server, loads deterministic fixtures, and reuses the same rendering/effect code as the real game so the artist can iterate on visuals without network or account setup.

