---
name: spaceminer-ui-review
description: Validate and present visual changes to the Spaceminer offline UI prototype. Use whenever changing prototype layout, typography, styling, components, screens, interaction states, scaling, or other rendered presentation under cmd/uiprototype or internal/uiprototype, and whenever the user asks to see or review prototype visuals.
---

# Spaceminer UI review

Treat a visual implementation as incomplete until its final 1920×1080 capture
has passed inspection and has been delivered to the user.

When the user asks whether a visible detail is intentional and it is actually
a defect or unresolved placeholder, fix it in the same turn and complete this
entire verification loop. Do not stop after diagnosing it or wait for a second
instruction to implement the correction.

## Verification loop

1. Build or test the affected prototype packages.
2. Run the actual Ebitengine prototype with deterministic representative data.
3. Capture the relevant state at exactly 1920×1080. Use launch-time category
   and preset flags when available so the capture is reproducible.
4. Inspect the full-resolution image yourself before mentioning or presenting
   it to the user.
5. Check all of the following:
   - text is readable and correctly prioritized;
   - nothing clips, overlaps, overflows, or escapes its container;
   - spacing, alignment, density, and available canvas are intentional;
   - every label, placeholder, value, icon, and indicator is optically centered
     on both axes within its control unless the design explicitly calls for a
     different alignment;
   - repeated controls are rendered through one shared primitive, and the
     capture checks every visible instance after a primitive changes;
   - every specimen contains component-specific content rather than generic
     filler;
   - selected, danger, empty, full, disabled, and overlapping states use the
     requested deterministic data correctly;
   - controls and affordances are visually understandable;
   - the interface preserves the GDC's calm, lightweight, world-first intent;
   - the capture answers a useful design question and is ready for feedback.
6. If any check fails, do not present that capture. Fix the implementation,
   rebuild, recapture, and inspect again. Repeat until it passes.
7. Preserve the accepted PNG under `artifacts/ui-prototype/` with a descriptive
   `1920x1080` filename.

Diagnostic captures are internal evidence, not design-review material.

## Alignment inspection

Never approve alignment by looking at coordinates alone. Text bounds and font
metrics can make mathematically centered content look displaced.

1. Render shared controls at their real size and at the supported text scales.
2. Inspect the full-resolution capture, including the top and bottom breathing
   room around text and icons.
3. Compare repeated instances of the same primitive across the entire screen.
4. Fix the primitive or its metric helper, never an individual call site.
5. Recapture every affected gallery category before approval.

## Screenshot delivery

Do not use workspace-path Markdown images: the T3 Code phone client can render
them as empty placeholders. Serve only `artifacts/ui-prototype/` through the
existing local screenshot server, or start one bound to the machine's
Tailscale IPv4 address:

```sh
python3 -m http.server 8765 \
  --bind "$(tailscale ip -4)" \
  --directory artifacts/ui-prototype
```

Verify the exact image URL returns HTTP 200 before handing it off. Provide a
normal clickable HTTP link to the accepted PNG. Never upload prototype captures
to a public host without explicit permission.

## Handoff

Lead with what changed and what was verified. Include:

- the accepted 1920×1080 screenshot link;
- the representative category, screen, and state shown;
- a brief honest note about any deliberate limitations still visible.

Do not claim readiness based only on compilation, tests, or code inspection.
