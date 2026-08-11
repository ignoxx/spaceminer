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
