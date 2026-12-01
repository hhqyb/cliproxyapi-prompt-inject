# Local overlay

Everything under `local/` is local-only. Upstream does not have this directory,
so rebasing onto a new upstream release never conflicts with it.

Current contents:

- `promptinject/`: dynamic plugin that injects a configurable system prompt into
  model requests. See `promptinject/README.md`.

Build artifacts are written to `plugins/` and configuration stays in
`config.yaml`; upstream already ignores both paths.

## Repository baseline

This checkout was imported as `v8.1.9` on branch `main` and tagged
`v8.1.9-baseline`. Local work happens on branch `local/promptinject`:

```bash
git remote add upstream https://github.com/router-for-me/CLIProxyAPI.git
git fetch upstream --tags
```

## Updating from upstream

```bash
git fetch upstream --tags
git rebase upstream/main        # or a release tag such as upstream/v8.2.0
cd local/promptinject
./build.sh
go test ./...
```

Rebuild the plugin after every upstream update. If upstream bumps the module
major version (`v8` to `v9`), update `require` / `replace` in
`local/promptinject/go.mod` and the `sdk/pluginabi` / `sdk/pluginapi` imports.
An upstream plugin ABI or schema change only requires a rebuild.

## Deploying

The host binary must be built with cgo enabled (the official Dockerfile uses
`CGO_ENABLED=1`). Copy the built plugin and keep the platform directory layout
relative to the configured `plugins.dir`:

```text
plugins/<GOOS>/<GOARCH>/prompt-inject.<ext>
```

Enable dynamic plugins and configure the plugin instance in `config.yaml`; use
`local/promptinject/config.snippet.yaml` as the template.
