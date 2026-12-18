# truffle-quota

Plan usage from the providers' usage endpoints, published as the truffle:quota event.

It is one Package of the [truffle Piglet](../../README.md) and installs on its own too:

```sh
pig install ./components/truffle-quota
```

The Package builds against [`pig-kit`](../pig-kit/README.md), which sits beside it in a checkout.

## Quota

The Quota overlay (`ctrl+shift+u`, `/quota` or the `ctrl+p` list) reads one event, `truffle:quota`. This Package
publishes it:

- For Codex (`openai-codex`), from the ChatGPT usage endpoint, with GET only and the login PiG already stores. This is
  off by default: turn on "Fetch quota from Codex" in the Truffle tab of `/settings`. "Quota refresh" is the time
  between fetches (1 to 60 minutes, default 5).
- For Claude Code, from `pig-claude-agent`, which publishes its own usage as `truffle:quota` (provider `claude`).

Any other extension can publish `truffle:quota` for its provider. The overlay shows the current model's provider; with
no quota for it the overlay says so.

The Truffle tab also has "Quota: credits and spend", "Quota: models", "Quota: history" and "Quota: analytics" to hide
those overlay sections, and "Live context figures" (on by default): while a message streams, the context figures on the
box follow the streamed text, marked with `~` until the provider's own count arrives.
