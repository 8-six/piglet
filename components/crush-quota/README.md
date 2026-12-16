# crush-quota

Plan usage from the providers' usage endpoints, published as the pig-crush:quota event.

It is one Package of the [pig-crush Piglet](../../README.md) and installs on its own too:

```sh
pig install ./components/crush-quota
```

The Package builds against [`crush-shared`](../crush-shared/README.md), which sits beside it in a checkout.

## Quota

The help row's quota chip and the Quota overlay (`ctrl+shift+u`, the `ctrl+p` list, a click on the chip) read one event,
`pig-crush:quota`. This Package publishes it:

- For Codex (`openai-codex`), from the ChatGPT usage endpoint, with GET only and the login PiG already stores. This is
  off by default: turn on "Fetch quota from Codex" in the Crush tab of `/settings`. "Quota refresh" is the time between
  fetches (1 to 60 minutes, default 5).
- For Claude Code, from `crush-provider-claude`, which publishes its own usage as `pig-crush:quota` (provider `claude`).

Any other extension can publish `pig-crush:quota` for its provider. The chip follows the current model's provider; with
no quota for it the chip is absent.

The Crush tab also has "Quota: credits and spend", "Quota: models", "Quota: history" and "Quota: analytics" to hide
those overlay sections, and "Live sidebar figures" (on by default): while a message streams, the sidebar's context and
speed follow the streamed text, marked with `~` until the provider's own count arrives.
