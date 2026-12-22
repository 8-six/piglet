# pig-quota

The plan usage of the model's provider, read from the provider's usage endpoint: `/quota` and a status line in PiG.

It runs in plain PiG and needs no frontend:

```sh
pig install ./components/pig-quota
```

The Package builds against [`pig-kit`](../pig-kit/README.md), which sits beside it in a checkout.

## What shows

- `/quota` opens a report with the current provider's windows, balance, model limits and other figures, or every
  provider's when the current one has none.
- The status line shows the current provider's windows, such as `5 hours 23% · 7 days 91%`.
- Each result is published on the `pig:quota` event, so a frontend can draw it its own way
  ([truffle](../../piglets/truffle/README.md) does, as its Quota overlay).

`pig-claude-agent` publishes Claude Code's usage on the same event, and so can any other extension for its provider.

## Settings

`<agent dir>/pig-quota/settings.json`, which truffle also shows as the Quota tab of `/settings`. **Every fetch is off
until you turn it on.** A fetch is one GET with the login PiG already stores, sent only to the provider's own host.

```json
{ "openkodo": true, "codex": true, "minutes": 5, "statusLine": true }
```

| Key           | Provider       |
| ------------- | -------------- |
| `codex`       | `openai-codex` |
| `openkodo`    | `openkodo`     |
| `openrouter`  | `openrouter`   |
| `anthropic`   | `anthropic`    |
| `kimi`        | `kimi-coding`  |
| `zai`         | `zai`          |
| `synthetic`   | `synthetic`    |
| `grok`        | `xai`          |
| `ollama`      | `ollama-cloud` |
| `opencodeGo`  | `opencode-go`  |
| `commandCode` | `commandcode`  |

`minutes` is the time between two fetches of a provider (1 to 60, default 5). `statusLine` set to `false` hides the
status line.
