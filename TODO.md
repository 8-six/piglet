# TODO

Live status of the work. `[x]` done, `[~]` in progress, `[ ]` not started, `[?]` waiting on an answer. Updated as work
moves. Nothing has been seen in a real kitty window unless said so. Items come from `REPORT.md` (review of 2026-12-07);
the IDs match its findings. All approved by the owner on 2026-12-07 and done the same day: `just check` passes and the
e2e is 204/204 (both run by me). Nothing is committed.

## Before web tools are turned on

- [x] S1: `web_fetch` checks the dialled address too, in the dialer's `Control` hook (loopback, private, link-local,
  unspecified, CGNAT), for redirects as well; tests include a name that resolves to 127.0.0.1.
- [x] S2: search, fetch and the claim wait follow the call's `ctx.Signal()`; a claimed call ends with an error after 2
  minutes without a result, and `crush-provider-claude` bounds its own wait the same way.

## Important

- [x] P1: the gate shows control characters in caret notation (`^[`, `^J`); unit test and an e2e with an ESC sequence.
- [x] P2: wrapped commands are also decided bare (`sudo`, `env`, `command`, `nice`, `timeout`, `/bin/rm`, and the
  scripts of `bash -c`, `sh -c` and `eval`); `docs/permissions.md` and the settings note say what is still out of reach.
- [x] S3: `crush-agents`, `crush-bg-tasks` and `crush-cache-aware-prune` tests run on `crush-shared/hosttest` (which
  gained `Await`); their own fake hosts are gone.
- [x] S4: one `viewerOf` registry in `frontend/session_viewer.go` replaces the per-viewer switches; a test checks every
  viewer is registered.
- [x] P3: `docs/PLAN.md` is marked historical. The `frontend/context` mentions left in `AGENTS.md` and
  `docs/agent-comparison.md` are dated log entries and stay. `TODO.md` is to be tracked: the owner commits it.

## Minor

- [x] S5: `frontend/session_todo_test.go`.
- [x] S6: one `subagent.RunContext` in `crush-agents`.
- [x] S7: `crush-shared/value.As` replaces the copies in crush, agents, ask, todo, web-tools, permissions and prune.
- [x] S8: `crush-checkpoints/internal/store`.
- [x] S9: `style.Strong` is the one bold escape; the toast, sidebar and working-row copies use it.
- [x] S10: `docs/permissions.md` says modes use micromatch globs.
- [x] S11: the permission dialog matches a multi-line title and keeps it on one row.
- [x] S12: the policy is cached by modification time and size, and a broken file warns once per change.
- [x] S13: `max_results` is clamped to 1–20.
- [x] P5: the web bus types live in `crush-shared/webbus`, used by both sides, so they cannot drift; the full claim,
  result, timeout and cancel sequence is tested in `crush-web-tools`.

## Ideas

- [x] `crush-shared/settingspage`: one `Tab` schema and an `Announcer` for every extension that publishes a page.
- [x] Brave gets `allowed_domains` and `blocked_domains` as `site:` and `-site:` terms.
- [x] `web_fetch` `prompt`: its description says only Claude Code uses it.

## Bugs found on the way (fixed)

- [x] `TestEveryOverlayDrawsTheSharedFooter` still globbed `frontend/context`, renamed to `ctxwindow`, so that package
  was never checked. It now scans every frontend package.
- [x] Every settings announcer replayed the first page it built on a later request, so a page that changed with the
  workspace (the `Project` file) was replayed stale. `settingspage.Announcer` replays the latest.

## SubQ provider (2026-12-07)

- [x] `extensions/crush-provider-subq` registers SubQ as provider `subq` (`subq-savant-latest`, `subq-savant-1.4`), with
  reasoning limited to low, high and max; `docs/subq.md`. No quota event: SubQ has no usage endpoint.
- [x] The provider has its name ("SubQ") and Bearer auth, and the model list is fetched from `GET /v1/models`
  (`refreshModels`): Savant as chat, Snap as classifiers on PiG's system-one API, retired IDs left out.
- [x] SubQ's encrypted reasoning token (`rt1.0.…`) showed as the thinking text: the chat now leaves it out (unit and e2e
  tests); the stored block keeps it for replay. Thinking levels minimal, medium and xhigh are sent as SubQ's low, high
  and max.
- [ ] Try a real call with a `SUBQ_API_KEY`: not done here (no key), so reasoning, tools, streaming, a Snap decision and
  the refresh inside PiG are unverified.

## Found on the way (open)

- [ ] `test/` checkpoints e2e ("keeps the file before each write…") is flaky: three runs alone gave 10/10, 9/10 and 0/10
  passing on 2026-12-07. Unrelated to the SubQ change; not yet investigated.

## Not seen

- [ ] P4: check the restructure, the permission dialog and the web tools in kitty, with one light and one dark theme.
  Needs a person at a real terminal.

## Claude provider (2026-12-07)

- [x] The "Claude Team" footer status and the Claude sidebar section are gone; usage is asked from Claude Code at the
  start of every turn and published as `pig-crush:quota`.
- [x] `/claude fast [on|off]`, `account [name] [now]`, `add <name>`, `remove <name>` replace `/claude-fast` and
  `/account`; accounts are Claude config directories run through Claude's own binary.
- [x] Provider extensions renamed `crush-provider-claude` and `crush-provider-subq`; the Claude provider id is `claude`
  with the display name "Claude". Event channels, the session entry type and `claude-bridge.json` keep their names.
- [ ] Not seen with a real Claude login or in kitty: usage refresh, account switch and `/claude add` login flow.
