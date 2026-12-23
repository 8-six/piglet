# piglin-core

The core extension of the [piglin Piglet](../../piglets/piglin/README.md). It only makes sense inside piglin.

## Install

```sh
pig install ./components/piglin-core
```

Needs [`pig-kit`](../pig-kit/README.md) beside it, as in a checkout.

## What it adds

- Crush tool cards.
- The live state the piglin frontend reads.
- The data of `/context`, `/tools`, `/cost` and `/prompts`, which the frontend draws. `/cost` includes what subagents
  spent.
- The settings pages relay.
