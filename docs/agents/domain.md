# Domain Docs

This is a single-context repository. Engineering agents must consume the game
design, domain vocabulary, and technical decisions before changing behavior.

## Before exploring or implementing

1. Read the relevant accepted documents under `GDC/`; they own game-design
   intent.
2. Read the root `CONTEXT.md`; it owns shared domain vocabulary.
3. Read the records under `docs/adr/` that touch the work; they own accepted
   technical decisions.
4. Read the relevant authored definitions under `content/src/` once present.

If these sources appear to conflict, surface the conflict instead of silently
choosing one. Do not resolve a game-design gap inside a technical ADR.

## Use the glossary's vocabulary

Use terms defined in `CONTEXT.md` in issue titles, implementation descriptions,
tests, and code. Avoid synonyms that the glossary explicitly rejects. If a
needed project-specific concept is absent, reconsider whether the term belongs
or raise it for domain modeling.

## Respect architectural decisions

Do not silently contradict an ADR. State the conflict explicitly and reopen the
decision with the user before implementation.
