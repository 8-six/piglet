# truffle-core

Crush tool cards, the live file the truffle frontend reads, the /context, /tools, /cost and /prompts reports, and the
settings relay. The /cost report adds the model usage that extensions record with `appendUsage`, such as subagent runs,
as one row per kind.

It is one Package of the [truffle Piglet](../../README.md) and installs on its own too:

```sh
pig install ./components/truffle-core
```

The Package builds against [`pig-kit`](../pig-kit/README.md), which sits beside it in a checkout.
