# crush-provider-claude

The claude provider: Claude models through the local claude command under your own Claude Code login.

It is one Package of the [pig-crush Piglet](../../README.md) and installs on its own too:

```sh
pig install ./components/crush-provider-claude
```

The Package builds against [`crush-shared`](../crush-shared/README.md), which sits beside it in a checkout.

## Claude

`crush-provider-claude` is a bridge to Claude Code. It descends from pigpen's `pig-claude-bridge` (same author, copied
and restructured; pigpen keeps its own copy) and registers the provider `claude`, whose Claude models run through the
local `claude` command under your own Claude Code login (install it and log in first; Claude Code's own traffic is the
only network use). PiG's tools are served to Claude Code, so every call runs under PiG's approvals.
`/claude fast|account|add|remove` toggles fast mode and manages the Claude accounts of the workspace. Its options are
the "Claude Code" page of `/settings`, stored in `<agent dir>/pig-crush/claude.json`; the old `claude-bridge.json` is
read until that file exists. The plan's usage is published as the `pig-crush:quota` event for the provider `claude`, so
the help row's quota chip and the Quota overlay show it.
