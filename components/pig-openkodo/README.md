# pig-openkodo

[OpenKodo](https://openkodo.ai) as a model provider, `openkodo/<model>`, in [PiG](https://github.com/Pi-in-Go/PiG) and
in any Piglet.

> [!CAUTION] Tested against a local server with the API's shape, **not against OpenKodo itself**. The shape comes from
> OpenKodo's [CLI](https://github.com/OpenKodo/openkodo-cli) and
> [Magpie plugin](https://github.com/OpenKodo/OpenKodo-magpie-plugin), read on 2026-12-22.

## Install

```sh
pig install ./components/pig-openkodo
export OPENKODO_API_KEY=ok_live_...   # or /provider login (/login in plain PiG), "Use an API key", OpenKodo
pig --model openkodo/glm-5.3
```

## Models

- The list comes from OpenKodo's catalog when PiG refreshes models (`/model` does it) and is kept for the next start.
- With a key, it lists what the key and plan may call.
- Before the first refresh, it lists the models every plan includes.
- Anthropic models use the Messages API, OpenAI's the Responses API, the rest Chat Completions.
- Reasoning efforts, image input, limits and off-peak prices come from the catalog.

## Plan usage

Set `openkodo` in [`pig-quota`](../pig-quota/README.md)'s settings.

## Environment

| Variable            | Meaning                                 |
| ------------------- | --------------------------------------- |
| `OPENKODO_API_KEY`  | key, when PiG stored none               |
| `OPENKODO_BASE_URL` | host, default `https://api.openkodo.ai` |
