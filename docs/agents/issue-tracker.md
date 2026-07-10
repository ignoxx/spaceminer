# Issue tracker: GitHub

Issues and implementation tickets for this repository live as GitHub issues in
`ignoxx/spaceminer`. Use the `gh` CLI for all operations.

## Conventions

- **Create an issue**: `gh issue create --title "..." --body "..."`.
- **Read an issue**: `gh issue view <number> --comments`.
- **List issues**: `gh issue list --state open --json number,title,body,labels,comments` with appropriate label and state filters.
- **Comment on an issue**: `gh issue comment <number> --body "..."`.
- **Apply or remove labels**: `gh issue edit <number> --add-label "..."` or `--remove-label "..."`.
- **Close an issue**: `gh issue close <number> --comment "..."`.

Infer the repository from the Git remote when commands run inside this clone.

## Publishing

When a skill says to publish to the issue tracker, create a GitHub issue. Create
blocking issues first so dependent issues can reference their issue numbers.
