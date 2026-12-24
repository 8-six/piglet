# pig-openrouter

OpenRouter's providers, routing rules, balance and warnings: `/openrouter`. Runs in plain PiG.

## Install

```sh
pig install ./components/pig-openrouter
```

Needs [`pig-kit`](../pig-kit/README.md) beside it, as in a checkout, and OpenRouter connected with `/login`.

## Use

| Command                  | Opens                                                       |
| ------------------------ | ----------------------------------------------------------- |
| `/openrouter`            | the providers of the model in use                           |
| `/openrouter model <id>` | the providers of another model                              |
| `/openrouter routing`    | the rules                                                   |
| `/openrouter account`    | warnings, balance, usage, limits, policy and the last reply |

- **Providers** has the price in and out per million tokens, the context and the uptime of the last 30 minutes, and says
  why one is left out. `●` is the one that answered last. Type to filter: a name, `zdr`, `tools`, `cache`, `fp8`, a
  country, or an input price such as `<0.5`. `enter` opens a provider to prefer, allow or block it.
- A `fast` or `flex` offer is left out until you prefer or allow it for that model; it has its own price.
- Some providers keep prompts only to detect abuse. They pass the rule for zero data retention unless your account
  forbids them at openrouter.ai/settings/privacy, which OpenRouter does not report.
- **Routing** has the other rules: fallback, zero data retention, data collection, sort, highest prices, precision and
  parameters. A bright value is set here; a dim one is OpenRouter's own, or says that it comes from the rules for all
  models or from your account.
- **Account** has the icon of a warning after its name while the balance, a limit or the key needs a look.
- A rule is for one model or for all. The one for the model goes over the other, and a provider blocked in either is
  blocked. The rules go in the `provider` object of each request to OpenRouter, over the one in `models.json`: of the
  chat, its summaries and subagents, and of extensions and scripts that ask for text, an image or a classification.
  OpenRouter's Images API knows no rule on price, precision, parameters or speed, so an image request goes without
  those; with `tee` it is not sent. Plain PiG gives an extension a say in the requests of the chat only.
- While the settings file cannot be read, the last rules stay. Without any, requests to OpenRouter are blocked until the
  file is fixed, without a restart. Plain PiG cannot block one: it sends OpenRouter a request without the prompt, which
  fails, and a summary goes as it is.
- A notice shows once per session when no provider or a single one passes the rules, a preferred one is failing or does
  not serve the model, the balance or a limit runs out, or the key expires.
- Plain PiG draws no frame around the screen, and a click beside it does not close it: press `esc`.
- The balance and usage are published on the `pig:quota` event, which `/quota` shows.

## Settings

`<agent dir>/pig-openrouter/settings.json`, or the OpenRouter tab of `/settings` in piglin.

```json
{
  "routing": { "data_collection": "deny", "ignore": ["novita"] },
  "models": { "deepseek/deepseek-v3.2": { "order": ["fireworks", "deepinfra/fp4"], "allow_fallbacks": false } },
  "lowBalance": 5
}
```

| Key          | Value                                                                                                                       | Default |
| ------------ | --------------------------------------------------------------------------------------------------------------------------- | ------- |
| `routing`    | the rule for all models, with the names of [OpenRouter's API](https://openrouter.ai/docs/guides/routing/provider-selection) | none    |
| `models`     | the rules of single models, by id                                                                                           | none    |
| `read`       | ask OpenRouter for providers and account while one of its models is in use or the screen is open                            | `true`  |
| `warnings`   | show notices                                                                                                                | `true`  |
| `lowBalance` | the balance in USD under which a notice shows                                                                               | `5`     |

Nothing is asked at startup. The key is sent only to the address of PiG's `openrouter` provider.
