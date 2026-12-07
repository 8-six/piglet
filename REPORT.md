# Review report, 2026-12-07

A paranoid review of the whole project at `08af84c` ("feat: major changes"). Nothing was changed except this file. The
only probe ran in the scratchpad through a `go test -overlay`, so the repository is as it was.

Decisions the owner already made, left closed here: the split into `extensions/crush-<name>` with `crush-shared` as the
one shared module, crush reading quota only from `pig-crush:quota`, `crush-provider-claude` keeping the reference's
behaviour (lint exclusions included), no delegation, and the "small frontend code in the root" rule.

## 1. Verdict

- **Standards:** 0 blockers, 4 important, 9 minor.
- **Spec** (AGENTS.md working agreements and the fifth-round owner answers): 0 blockers, 3 important, 3 minor.
- `just check` passes (gofmt, mdformat, golangci-lint, `go test -race` in all 14 modules, piglet validate with 12
  extensions). It was run for this review and exited 0. The e2e suite was 203/203 at the end of the last session and was
  not run again.

**Safe to push as it stands?** Yes, as long as `crush-web-tools` stays off, which is its default. Before anyone turns
web tools on, fix S1 (the private-address check can be bypassed) and S2 (a call can hang and cannot be cancelled).

## 2. Worst on each axis

- **Standards:** S1. `web_fetch` refuses only private addresses typed as IP literals. A hostname that resolves to
  loopback or to a cloud metadata address gets through.
- **Spec:** P1. The permission dialog draws the command the model wrote without stripping control characters. The one
  screen where the user must see exactly what will run can be spoofed (**HYPOTHESIS**).

## 3. Standards

### Important

**S1. `web_fetch` private-address check is literal-only** (`extensions/crush-web-tools/internal/fetch/fetch.go:117`)

- **What happens.** `Check` looks only at the host string as written: `localhost`, `*.localhost`, or an IP literal.
- **Reproduced.** Probed with an overlay test:
  - `http://localtest.me/` → allowed (resolves to 127.0.0.1)
  - `http://127.0.0.1.nip.io/` → allowed
  - `http://2130706433/` → allowed
  - `http://100.64.0.1/` → allowed (CGNAT, Tailscale)
  - `[::ffff:127.0.0.1]` → refused, correctly
- **Why it matters.** The model, or a page it fetched that tells it what to fetch next, can read local services and
  `169.254.169.254`-style metadata endpoints through any DNS name. Redirect targets go through the same `Check`, so they
  have the same gap.
- **Smallest fix.** Check the address actually dialled: give the client a `net.Dialer` with a `Control` func (or a
  custom `DialContext`) that refuses loopback, private, link-local, unspecified and `100.64.0.0/10` addresses after
  resolution. Keep `Check` for the early, readable error. Add tests with a stub resolver.

**S2. Web tools ignore cancellation, and a claimed call can wait forever** (`extensions/crush-web-tools/tools.go:65`,
`:97`, `:114`; `events_answer.go:71-88`)

- **What happens.**
  - Search, fetch and `byProvider` all run on `context.Background()`, so esc does not stop a 20–30 s request.
  - In `claimed`, once a `Pending` answer arrives the timer is stopped. `ctx.Done()` is Background and never fires, so
    if the second answer never comes, the tool call blocks for good.
  - Two ways the second answer never comes: `crush-provider-claude` restarts, or `AwaitWebTool` (also on Background, at
    `crush-provider-claude/events_web.go:65`) never returns.
- **Smallest fix.** Use `ctx.Signal()` with a Background fallback, as `crush-agents` already does in `runContext`.
  Replace the stopped timer with an overall deadline, for example the fetch timeout plus a margin.

**S3. Four modules still carry their own fake PiG host in tests** (`crush-agents/host_test.go`,
`crush-bg-tasks/host_test.go`, `crush-cache-aware-prune/host_test.go`, `crush-provider-claude/fakehost_test.go`)

- **What happens.** About 1,040 lines of near-identical fake host sit next to `crush-shared/hosttest` (409 lines), which
  only crush, ask, base24, checkpoints and todo use.
- **Why it matters.** AGENTS.md: "A second copy of a pattern is a bug."
- **Smallest fix.** Move agents, bg-tasks and prune onto `hosttest`, extending it where they need more.
  `crush-provider-claude` may stay as it is, under the port exception.

**S4. The frontend `session` is a god object with repeated viewer switches** (`frontend/session.go`,
`session_viewer.go`)

- **What happens.** 44 fields, 206 methods across ~45 files, and 29 `case viewer…` branches spread across files. A new
  overlay needs edits in many places (Shotgun Surgery, Repeated Switches).
- **Smallest fix.** A `viewer` interface (`Key`, `View`, `Hot`, `Close`) held in one field, with one registry map from
  `viewerKind` to it. This removes most switches and makes "every overlay follows the standard" checkable in one place.
  This is a judgement call and the biggest complexity win available.

### Minor

- **S5. `session_todo.go` has no `session_todo_test.go`** (`frontend/session_todo.go`). It is the only source file that
  breaks the "every `x.go` has `x_test.go`" rule.
- **S6. `runContext` is written twice in one module:** `crush-agents/agents.go:173` and
  `crush-agents/internal/subagent/manager.go:600`. Keep the internal one and call it from both.
- **S7. Tiny any-to-string helpers are copied about 12 times:** `str` / `text` / `as[T]` in crush, agents, prune, ask,
  todo (twice: `todo.go:102` and `cards_todo.go:63`), web-tools, permissions and quota. At least the two in crush-todo
  can become one. A `crush-shared` helper is an option, but it needs the owner's approval because it widens the shared
  module.
- **S8. `crush-checkpoints/store` sits at the module root rather than `internal/store`.** AGENTS.md says logic that
  needs no SDK goes in `internal/<name>`. As it is, any module could import it.
- **S9. Raw SGR codes outside `frontend/style`:** a bold `"\x1b[1m"` in `frontend/session_toast.go:66`. Add
  `style.Bold`, as `style/paint.go` already does for dim. The `\x1b[0m` resets in `session.go` and `session_modals.go`
  are fine.
- **S10. Two wildcard engines with different semantics:**
  - `crush-permissions/subject.go` uses `*`/`?` matching with a trailing-`" *"` rule.
  - `crush-agents/internal/glob` uses micromatch, with braces, negation and extglob.
  - The same rule string can match differently in the main session and in a mode. Owner-sanctioned split, but it is not
    written down. Add one line to `docs/permissions.md`.
- **S11. Permission dialog parsing depends on the gate's title format** (`frontend/dialog/permission.go:10`). The regexp
  falls back to the plain selector for any subject with a newline, because `.` does not match `\n`. A multi-line bash
  heredoc gets the old look. Either use `(?s)`, or have the gate fold newlines in `Title`.
- **S12. Permission policy is re-read on every tool call** (`crush-permissions/gate.go:48`). It is cheap, but a broken
  file sends a warning toast on every call. Cache it by mtime and warn once per change.
- **S13. `web_search` `max_results` is turned into an int with no lower bound check after `min`**
  (`crush-web-tools/tools.go:61`). 0.5 becomes 0, which is guarded later only by Brave's `max(q.Max, 1)`. SearXNG and
  Jina ignore it, so `filter` may cut to 0 results. Use `max(1, …)`.

## 4. Spec

### Important

**P1. The permission dialog draws model text without stripping control characters** (**HYPOTHESIS**;
`frontend/dialog/permission.go:22-26`, `crush-permissions/gate.go:25`)

- **What happens.** The bash subject goes from the model's JSON through `Title` into `palette.Fg(…, value)` as it is.
  Tool cards strip ESC (`crush-shared/rowtext/rows.go:28`), but this path does not. A command with `\u001b[2K` or cursor
  moves could rewrite the Subject row to show something harmless.
- **To prove it.** Run an e2e with the faux provider running `Run: ext tool bash {"command":"rm x\u001b[2K\u001b[1Gls"}`
  under an `ask` rule, and capture the pane.
- **Fix.** Strip C0/C1 controls in `Title` (or in `permission()`) and show them as `^[`.

**P2. Permission rules are easy to sidestep, and the docs do not say so** (`crush-permissions/subject.go:30-57`,
`docs/permissions.md`)

- **What happens.** A rule matches each command's words as written. All of these escape a `"rm *": "deny"` rule:
  - `/bin/rm x`
  - `command rm x`
  - `env rm x`
  - `sudo rm x`
  - `bash -c 'rm x'`
  - `eval "rm x"`
  - `> file` redirections, which write without any command word.
- **Why it matters.** The privacy and safety agreement implies the gate protects. It is only a convenience, as in
  pigpen.
- **Smallest fix.** Say so plainly in `docs/permissions.md` and the settings note. Optionally, normalise the first word
  by basename and unwrap `command`, `env`, `sudo`, `nice`, `timeout`, `bash -c` / `sh -c`, with a test per wrapper.

**P3. Stale status and docs.** AGENTS.md says "`TODO.md` is the live status", but:

- `TODO.md` is untracked, so it was left out of the commit.
- `TODO.md` still says "Nothing here is committed yet" and names paths that are gone (`frontend/quotaview`,
  `frontend/internal/prune`, `frontend/todo`, `frontend/context`).
- `AGENTS.md` and `docs/agent-comparison.md` still mention `frontend/context`.
- `docs/PLAN.md` names `frontend/mouse`, `extensions/crush/cards.go`, `extensions/crush-ask/ask.go`,
  `extensions/pig-crush/...` and more.

The owner decides whether `TODO.md` should be tracked. In any case, refresh its header and paths, and mark PLAN.md as
historical or update it.

### Minor

- **P4. Not seen in kitty.** None of the restructure, the permission dialog, the web tools or the moved frontend files
  has been seen in a real terminal. The agreement asks for this to be said each time, and it is said here.
- **P5. No e2e for the Claude-model web answer path** (Ask → Pending → result over `pig-crush:web:*`). Only Go unit
  tests cover it, on each side separately. A fake bus test that wires `crush-web-tools`' `answers` against
  `crush-provider-claude`'s `answerWebAsk` would catch protocol drift between the two mirrored structs (`Answer` and
  `webAnswer`).
- **P6. The Quota `User-Agent` names the project** (`crush-quota/providers/codex/fetch.go:23`: `pig-crush-quota`). This
  is generic and not personal, so it is allowed by the privacy rule. It is listed only so that nobody adds a version or
  host name to it later.

## 5. Implementation ideas (not defects)

- **One `viewer` registry** (see S4). It would also let `TestEveryOverlayDrawsTheSharedFooter` walk the registry instead
  of a hand list.
- **A `crush-shared/settings` page builder.** web-tools uses typed structs (`Tab`, `TabGroup`, `TabField`), while
  permissions builds `map[string]any` by hand, and the `pig-crush:settings` channel constants are repeated in each
  module. One typed schema plus an `Announce(ctx, page)` helper removes three copies of the once-subscribe-and-emit
  code. This needs owner approval, as it widens crush-shared.
- **Domain filters for `web_search` on the server side.** For Brave, add `site:` terms to the query so `Allowed` does
  not shrink the result count after the fact.
- **`web_fetch` `prompt` is accepted and ignored.** Either say so in its description or drop it from the schema when
  Claude is not the runner.

## 6. Checked and OK

- `just check`: exit 0, run for this review.
- No POST, PUT, PATCH or DELETE outside `crush-provider-claude`. Grepped for `http.Method(Post|Put|Patch|Delete)` and
  `"POST"`.
- Web tools are off by default (`config` zero value), keys come from PiG's credential store or the environment and are
  never logged, and search requests do not follow redirects, so a key cannot reach another host (`search.go:104-113`).
- Fetch sizes are bounded (5 MiB read, 50 KiB returned, rune-safe cut) and redirects are capped at 5, each one checked.
- Permissions:
  - Most-restrictive across a bash line's commands.
  - A top-level `"*"` is always the default.
  - Fail-closed without UI or when the dialog errors.
  - A dismissed dialog denies.
  - Session grants reset on session start.
  - A broken file allows everything but warns. This is a choice; noted in S12.
- Command substitution (`x=$(rm …)`) is walked by `syntax.Walk`, so the inner `rm` is decided.
- Checkpoints store: writes through `os.Root`, staged restore with rollback, symlink-swap tests present
  (`store/workspace_test.go`).
- Quota fetch is opt-in per provider, GET only, with a 15 s timeout, and a failed publish is retried.
- Glyphs: no glyph literals outside `frontend/style/glyphs.go`. Colours: no literal colours outside `frontend/style`.
- Test-file rule: every non-test `.go` has a `_test.go` except `frontend/session_todo.go` and the `fakeclaude` testdata
  binary (fine).

## 7. Could not verify

- **P1 spoofing.** Needs the faux-provider e2e described above, or a manual run in kitty.
- **S2 hang in a live session.** Needs a Claude-model session where Claude Code is killed between its WebSearch and the
  result.
- **Quota fetchers and search backends.** No live endpoint was called, by rule.
- **Real-terminal look of everything since the restructure.** Needs a kitty session, plus one light theme
  (`builtin-solarized-light`) and one dark theme.
