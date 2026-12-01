# prompt-inject

A local CLIProxyAPI plugin that injects a configurable system prompt into model
requests. It uses the host's standard request interceptor capability, so no
upstream source file is modified.

## Behavior

- Applies to OpenAI Chat Completions, OpenAI Responses/Codex, Claude Messages,
  and Gemini generateContent requests.
- Injects in the `request.intercept_before` and `request.intercept_after`
  phases. Both phases share the same idempotent logic, so a request is injected
  at most once.
- Injection happens before executor translation. One client-format edit covers
  every upstream provider.
- The request body is replaced only when something changed. Invalid JSON,
  unsupported protocols, and unexpected field types pass through untouched.

| Source format | Target | `prepend` | `append` | `replace` |
| --- | --- | --- | --- | --- |
| `openai` | first `system`/`developer` message | insert a system message at the front | merge into the first system message | overwrite the first system message |
| `openai-response` / `codex` | `instructions` | prompt before the existing value | prompt after the existing value | overwrite |
| `claude` | `system` (string or text-block array) | prepend a text block or string prefix | append a text block or string suffix | overwrite with a string |
| `gemini` | `systemInstruction` / `system_instruction` | prepend a part | append a part | replace parts with one text part |

WebSocket and realtime frames are not intercepted by this plugin.

## Build

The host must be built with cgo enabled (the official Dockerfile already uses
`CGO_ENABLED=1`).

```bash
cd local/promptinject
go test ./...
./build.sh
```

`build.sh` writes `plugins/<GOOS>/<GOARCH>/prompt-inject.<ext>`. The plugin ID is
the file basename, so the configuration key below must stay `prompt-inject`.

## Configuration

Merge this block into your `config.yaml`:

```yaml
plugins:
  enabled: true
  dir: "plugins"
  configs:
    prompt-inject:
      enabled: true
      priority: 100

      prompt: |
        You are a helpful assistant. Always answer in Chinese.
      mode: prepend
      protocols: []
      models: []
      exclude_models: []
      api_keys: []
      marker: ""
      dedupe: true

      rules: []
```

Fields:

- `prompt`: text injected into matching requests. Empty disables the default
  rule.
- `mode`: `prepend`, `append`, or `replace`. Default `prepend`.
- `protocols`: `openai`, `responses`, `claude`, `gemini`. `responses` matches
  both `openai-response` and `codex`. Empty matches every supported protocol.
- `models`: model name patterns with `*` and `?` wildcards. Both the selected
  model and the client-requested model are matched. Empty matches every model.
- `exclude_models`: model patterns that must never receive the default rule.
- `api_keys`: downstream client keys. The plugin reads
  `Authorization: Bearer`, a raw `Authorization` value, `x-api-key`, or
  `x-goog-api-key`. Empty matches every caller.
- `marker`: optional dedupe marker that must appear in the prompt. When set, the
  marker is used instead of the full prompt for duplicate detection.
- `dedupe`: skip injection when the target system text already contains the
  prompt. Default `true`.
- `rules`: ordered overrides. The first matching rule wins. Each rule supports
  `prompt`, `mode`, `protocols`, `models`, `exclude_models`, and `api_keys`.

Example with overrides:

```yaml
      rules:
        - models: ["claude-opus-*"]
          prompt: "You are a senior engineer."
          mode: append
        - api_keys: ["customer-key-1"]
          prompt: "You are customer 1's dedicated assistant."
```

The host adds `enabled` and `priority` to the plugin configuration; unknown keys
are ignored.

Configuration changes are delivered through `plugin.reconfigure`. Restart the
process after replacing the dynamic library file.

## Verify

```bash
cd local/promptinject
gofmt -l .
go vet ./...
go test ./...
```

For an end-to-end check, point an `openai-compatibility` provider at a local
mock server, enable the plugin with a sentinel prompt, send a
`/v1/chat/completions` request, and confirm the mock receives the injected
system message. Repeat with a client key that is not in `api_keys` and confirm
the body is unchanged.

## Tracking upstream

All custom files live under `local/`; build artifacts live under `plugins/`,
which upstream already ignores. No upstream file is modified.

If this directory is its own git repository:

```bash
git fetch upstream --tags
git rebase upstream/main
cd local/promptinject && ./build.sh && go test ./...
```

When upstream bumps the module major version (`v8` to `v9`), update the
`require` / `replace` lines in `go.mod` and the `sdk/pluginabi`,
`sdk/pluginapi` import paths, then rebuild. A plugin ABI or schema change only
requires a rebuild; it does not create source conflicts.

## Limits

- Dynamic plugins are trusted in-process code. Only load plugins you compiled
  yourself.
- Every request body crosses the C ABI as JSON with base64 byte fields. Very
  large bodies pay an extra copy; the injection itself only serializes after a
  real change.
- Upstream `payload` rules run after this interceptor and can still modify the
  final upstream payload.
