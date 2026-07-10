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

`content/src/` is deliberately short and is the only source-content directory.
It should remain pleasant for people and future editor tools to read and edit;
the MVP creates validated runtime snapshots directly, rather than requiring a
checked-in generated-content directory.

## Client editing principles

Keep gameplay simulation and client presentation separate. Make client visuals
easy to change without a game-server connection: the `showcase` executable is
the offline presentation laboratory for ships, asteroid cracks, lasers, trails,
shaders, bloom, anti-aliasing, and stat bars. Missing assets must render a
clear placeholder and be reported by validation.
