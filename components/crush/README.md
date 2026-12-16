# crush

Crush tool cards, the live file the pig-crush frontend reads, the /context, /tools, /cost and /prompts reports, and the
settings relay. The /cost report adds the model usage that extensions record with `appendUsage`, such as subagent runs,
as one row per kind.

It is one Package of the [pig-crush Piglet](../../README.md) and installs on its own too:

```sh
pig install ./components/crush
```

The Package builds against [`crush-shared`](../crush-shared/README.md), which sits beside it in a checkout.
