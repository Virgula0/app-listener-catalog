# app-listener-catalog

The catalog of sensitive directories [app-listener](https://github.com/Virgula0/app-listener) guards:
where each app keeps its secrets, which binaries may open them, and which launches of those binaries
are refused.

A whitelist line is access to a secret, so every change here is a security change.

## Layout

| Path | Content |
|---|---|
| `catalog.yaml` | The version, the oldest app-listener it works with, and the entry files in the order the installer offers them |
| `entries/*.yaml` | The entries, with the reason for each rule beside it |
| `sets.yaml` | Lists several entries share (`whitelist_use`, `{use: <name>}`) |
| `app-listener-catalog.pub` | The key releases are signed with |
| `tools/compile/` | Turns the YAML into the one flat `catalog.json` app-listener reads |

The fields are documented on `CandidateDir` in app-listener's
[`internal/install/catalog.go`](https://github.com/Virgula0/app-listener/blob/main/internal/install/catalog.go).
Where a comment names a file below `docs/` or `internal/`, it is in that repository.

## Rules

- `["*"]` is every event. An empty or missing event list is refused.
- `id` and `name` never change: code finds an entry by its id, a configured host by its name.
- An entry is never deleted. `removed: <reason>` stops the installer offering it, and hosts that guard
  it keep their section, its launch rules and their vault.
- A `whitelist` or `lib_dir_writers` line you drop also goes in `retired`, or hosts that have it keep it.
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

## Releasing

1. In a pull request, raise `version` in `catalog.yaml`. If an entry uses something new in app-listener,
   set `min_app` and `min_prerelease` to the first versions that have it.
2. CI compiles the catalog, runs app-listener's checks on it, and lists in the run's summary every
   change since the last release. Read that list: each `+ ... whitelist` line is access to a secret.
3. Merge. The Release workflow repeats those checks on `main` and waits for an approval, then signs
   `index.json` and publishes `v<version>`. A merge that doesn't raise the version releases nothing.
4. In app-listener, `make catalog-sync` embeds the signed release.

Never delete or edit a release: each index continues the one before it, and clients refuse an older one.
