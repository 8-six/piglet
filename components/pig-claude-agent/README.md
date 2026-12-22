# pig-claude-agent

The claude provider: Claude models through the local claude command under your own Claude Code login.

It is one Package of the [truffle Piglet](../../README.md) and installs on its own too:

```sh
pig install ./components/pig-claude-agent
```

The Package builds against [`pig-kit`](../pig-kit/README.md), which sits beside it in a checkout.

## Claude

`pig-claude-agent` is a bridge to Claude Code. It descends from pigpen's `pig-claude-bridge` (same author, copied and
restructured; pigpen keeps its own copy) and registers the provider `claude`, whose Claude models run through the local
`claude` command under your own Claude Code login (install it and log in first; Claude Code's own traffic is the only
network use). PiG's tools are served to Claude Code, so every call runs under PiG's approvals.
`/claude fast|account|add|remove` toggles fast mode and manages the Claude accounts of the workspace. Its options are
the "Claude Code" page of `/settings`, stored in `<agent dir>/pig-claude-agent/claude.json`; the old
`claude-bridge.json` is read until that file exists. The plan's usage is published as the `pig:quota` event for the
provider `claude`, so the Quota overlay shows it.

Without `provider.plan`, the subscription plan (which decides the models that get 1M context) is read from
`claude auth status` and kept in `<agent dir>/pig-claude-agent/plans.json`. Only the first start waits for it; later
starts use the stored plan and check it in the background, so a new subscription applies from the second start.
