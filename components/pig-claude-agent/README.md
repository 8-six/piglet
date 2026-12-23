# pig-claude-agent

The `claude` provider: Claude models through your local Claude Code login.

## Install

```sh
pig install ./components/pig-claude-agent
```

Needs [`pig-kit`](../pig-kit/README.md) beside it, as in a checkout.

## Setup

1. Install the `claude` command and log in.
1. Pick a `claude/<model>` model.

The models are offered only when `claude` is installed and logged in, with an account profile, or with `provider.plan`
set. After a login, restart PiG.

PiG's tools are served to Claude Code, so every call runs under PiG's approvals. The only network traffic is Claude
Code's own.

## Commands

- `/claude fast` toggles fast mode.
- `/claude account`, `add` and `remove` manage the Claude accounts of the workspace.

## Settings

The "Claude Code" page of `/settings`, stored in `<agent dir>/pig-claude-agent/claude.json`. The older
`claude-bridge.json` is read until that file exists.

Without `provider.plan`, the subscription plan (which decides the 1M context models) comes from `claude auth status` and
is kept in `plans.json` of the cache directory. Until it is stored, a start on a `claude` model waits for it; any other
start offers the Claude models a moment later. A new subscription applies from the second start.

## Plan usage

Published on the `pig:quota` event, which [`pig-quota`](../pig-quota/README.md) shows.

## Origin

From pigpen's `pig-claude-bridge`, same author. pigpen keeps its own copy.
