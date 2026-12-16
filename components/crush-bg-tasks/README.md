# crush-bg-tasks

A bash tool that can run commands in the background, with /bg to send a running command there or stop a job.

It is one Package of the [pig-crush Piglet](../../README.md) and installs on its own too:

```sh
pig install ./components/crush-bg-tasks
```

The Package builds against [`crush-shared`](../crush-shared/README.md), which sits beside it in a checkout.

## Bash

`bash` can run commands in the background and returns a log path for the read tool. Use `/bg stop <id>` to stop a job,
or `/bg` or `ctrl+shift+b` to background a running command.
