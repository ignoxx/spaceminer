# Spaceminer working guide

## Read first

Before changing game behaviour, read the relevant documents in this order:

1. `GDC/` — accepted game design source of truth. Do not rewrite its intent
   accidentally while implementing technical work.
2. `CONTEXT.md` — shared game-domain vocabulary.
3. Relevant records in `docs/adr/` — agreed technical constraints and
   decisions.
4. Relevant authored content in `content/src/` once that directory exists.

When the GDC, the domain glossary, and an ADR appear to disagree, surface the
conflict instead of silently choosing one. The GDC owns game-design intent;
ADRs own the technical implementation decision that fulfils it.

The GDC is final game design authored by the project's artist/idea designer.
Client/server work must implement it rather than extend, simplify, rebalance,
or fill design gaps with new gameplay rules. Escalate only unanswered design
points that could create a softlock, exploit, major contradiction, or genuine
implementation blocker; label them as design risks for the designers rather
than resolving them inside a technical ADR.

## Planned repository shape

```text
GDC/                 Accepted game-design documents; keep at repository root.
CONTEXT.md           Game-domain glossary.
docs/adr/            Short technical decision records.
proto/               Engine-neutral Protobuf protocol definitions.
cmd/                 Executable entry points: server, client, showcase, bot,
                     and content tooling.
internal/            Go implementation packages.
content/
  src/               Human-authored, versioned content definitions.
    public/           Safe to send to clients: ships, biomes, UI/presentation
                      references, and public stats.
    server/           Server-only rules, including hidden loot probabilities.
  assets/             Source visual and audio assets, including Kage shaders.
```

## Client editing principles

Keep gameplay simulation and client presentation separate. Make client visuals
easy to change without a game-server connection: the `showcase` executable is
the offline presentation laboratory for ships, asteroid cracks, lasers, trails,
shaders, bloom, anti-aliasing, and stat bars. Missing assets must render a
clear placeholder and be reported by validation.

## Agent skills

### UI prototype visual review

For every visual change under `cmd/uiprototype` or `internal/uiprototype`, use
the project-local `spaceminer-ui-review` skill at
`.agents/skills/spaceminer-ui-review/SKILL.md`. A visual change is incomplete
until the agent has captured and inspected the actual prototype at 1920×1080,
fixed all presentation failures it found, and provided the accepted screenshot
to the user through the Tailscale-only screenshot server. When the user points
out a possible visual defect and it is not intentional, fix and verify it in
the same turn without waiting for a follow-up implementation request.
All reusable controls must have one shared drawing primitive. Alignment defects
must be corrected in that primitive rather than patched at individual specimen
call sites. Every visual review must explicitly inspect optical vertical
centering for text, placeholders, icons, and indicators across all visible
instances and supported text scales.

### Issue tracker

Issues live in GitHub Issues for `ignoxx/spaceminer`. See
`docs/agents/issue-tracker.md`.

### Triage labels

The repository uses the canonical five-role triage vocabulary. See
`docs/agents/triage-labels.md`.

### Domain docs

This is a single-context repository with `CONTEXT.md` and `docs/adr/` at the
root. See `docs/agents/domain.md`.

## Engineering rules

- Mutable game state has exactly one owning actor and is modified only while
  that actor processes messages.
- Actors and goroutines communicate through messages. Never share or directly
  mutate another actor's state; message payloads must be immutable or treated
  as immutable after sending.
- Do not use application-level mutexes to coordinate game state. Preserve actor
  ownership and solve coordination through messages.
- Implement the smallest complete solution that satisfies the current ticket,
  GDC, and ADRs. If a problem can be solved simpler, propose it.
- Prefer cohesive local code. Extract shared logic only when real duplication
  or a required shared invariant exists.
- If a tradeoff is required, choose correctness and robustness over short-term
  convenience, without expanding beyond the accepted MVP scope.
- Preserve unrelated changes and avoid unrelated refactors.
- Optimize from measurements without weakening accepted behavior.
- Use `ctx.Forward(pid)` for the exact current message when the forwarding actor
  should become its sender. Use `ctx.Send(pid, msg)` for new or transformed
  messages. `Forward` does not preserve the original sender.
