# pig-openkodo

[OpenKodo](https://openkodo.ai) as a model provider: `openkodo/<model>`, in plain PiG and in any Piglet.

```sh
pig install ./components/pig-openkodo
export OPENKODO_API_KEY=ok_live_...   # or /login, "Use an API key", OpenKodo
pig --model openkodo/glm-5.3
```

## Models

The list comes from OpenKodo's catalog when PiG refreshes the providers' models (opening `/model` does it) and is kept
for the next start. With a key it holds what the key and its plan may call. Until the first refresh it holds the models
every plan includes, so a model can be chosen at once.

Each model speaks its vendor's protocol, which PiG streams itself: Anthropic's the Messages API, OpenAI's the Responses
API and every other one Chat Completions. Reasoning efforts, image input, limits and off-peak prices are the catalog's.

## Plan usage

[`pig-quota`](../pig-quota/README.md) reads it: set `openkodo` in its settings.

## Settings

| Variable            | What it does                                    |
| ------------------- | ----------------------------------------------- |
| `OPENKODO_API_KEY`  | the key, when `/login` stored none              |
| `OPENKODO_BASE_URL` | another host, default `https://api.openkodo.ai` |

## What was verified

The API's shape comes from OpenKodo's own [CLI](https://github.com/OpenKodo/openkodo-cli) and
[Magpie plugin](https://github.com/OpenKodo/OpenKodo-magpie-plugin), read on 2026-12-22. The provider was run against a
local server with that shape, **not against OpenKodo itself**.
