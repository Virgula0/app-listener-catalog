# app-listener-catalog

The catalog of sensitive directories [app-listener](https://github.com/Virgula0/app-listener) guards:
where each app keeps its secrets, which binaries may open them, and which launches of those binaries
are refused.

A whitelist line is access to a secret, so every change here is a security change.

## Layout

| Path | Content |
|---|---|
| `catalog.yaml` | The version, and the entry files in the order the installer offers them |
| `entries/*.yaml` | The entries, with the reason for each rule beside it |
| `sets.yaml` | Lists several entries share (`whitelist_use`, `{use: <name>}`) |
| `tools/compile/` | Turns the YAML into the one flat `catalog.json` app-listener reads |

The fields are documented on `CandidateDir` in app-listener's
[`internal/install/catalog.go`](https://github.com/Virgula0/app-listener/blob/main/internal/install/catalog.go).
Where a comment names a file below `docs/` or `internal/`, it is in that repository.

## Rules

- `["*"]` is every event. An empty or missing event list is refused.
- `id` and `name` never change: code finds an entry by its id, a configured host by its name.
- A whitelist line you drop also goes in `retired`, or hosts that have it keep it.
- Never whitelist a program that prints, copies or sends a file its caller names (`cat`, `git`,
  `docker`, an interpreter). If the app itself can, refuse those launches with `launch_rules`, or
  leave the app out and say why in a comment.
- Quote a value that starts with `%`, `-` or a digit. Anchors, aliases, merge keys, tags, nulls and
  duplicate keys are refused.

## Changing an entry

In an app-listener checkout, where this repository is the `catalog/` submodule:

```sh
git submodule update --init catalog
# edit catalog/entries/*.yaml
make catalog-dev
```

`make catalog-dev` compiles the YAML and runs the tests that load the result. To compile only:

```sh
cd tools/compile && go test ./... && go run . -o /tmp/catalog.json ../..
```
