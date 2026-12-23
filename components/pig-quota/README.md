# pig-quota

Plan usage of the model's provider: `/quota` and a status line. Runs in plain PiG.

## Install

```sh
pig install ./components/pig-quota
```

Needs [`pig-kit`](../pig-kit/README.md) beside it, as in a checkout.

## Use

- `/quota` shows the current provider's windows, balance and limits, or every provider's when it has none.
- The status line shows the windows, such as `5 hours 23% · 7 days 91%`, or the balance of a provider without any.
- Results are published on the `pig:quota` event. piglin draws them in its Quota overlay. Other extensions can publish
  there too, as `pig-claude-agent` and `pig-openrouter` do.

## Settings

`<agent dir>/pig-quota/settings.json`, or the Quota tab of `/settings` in piglin.

**Every fetch is off until you turn it on.** A fetch is one GET with the login PiG stores, sent only to the provider.

```json
{ "openkodo": true, "codex": true, "minutes": 5, "statusLine": true }
```

| Key           | Provider       |
| ------------- | -------------- |
| `codex`       | `openai-codex` |
| `openkodo`    | `openkodo`     |
| `anthropic`   | `anthropic`    |
| `kimi`        | `kimi-coding`  |
| `zai`         | `zai`          |
| `synthetic`   | `synthetic`    |
| `grok`        | `xai`          |
| `ollama`      | `ollama-cloud` |
| `opencodeGo`  | `opencode-go`  |
| `commandCode` | `commandcode`  |

- `minutes`: time between fetches, 1 to 60, default 5.
- `statusLine`: `false` hides the status line.
