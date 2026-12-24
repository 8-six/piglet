# Patches

Changes to PiG itself, for what its extension and frontend APIs cannot do. `piglin` is built from the release in
`upstream.json` with the patches applied in the order of their numbers; the extensions keep using the released SDK.

```sh
just patch            # write .pig/source: the release, then one commit per patch
just export-patches   # write the commits of .pig/source back to patches/
```

`just build` runs `just patch` first, which does nothing while the source is current.

## Names

Every patch is a file of this folder, `<number>-<area>-<topic>.patch`.

| Numbers       | Patches                                        |
| ------------- | ---------------------------------------------- |
| `0001`–`8999` | PiG, one commit each in `.pig/source`, no gaps |
| `9001`–`9999` | a Go module of `modules` in `upstream.json`    |

The area of a patch of a module is the module's name there (`chroma`). It has no other use as an area.

## Change or add a patch

1. Edit `.pig/source` and commit. Amend a patch with `git commit --fixup` and `git rebase --autosquash upstream`.
1. End the message with `Patch: <area>-<topic>.patch`. The export puts the number of the commit's place before it.
1. Run `just export-patches`, then `just test-e2e`.

One patch makes one change and brings its own test. New code goes into new files, so a hunk in a file of PiG's stays
small. Tests of PiG's that state what a patch changes are left as they are.

## Go modules

`modules` in `upstream.json` names the release of each dependency of the frontend that has patches, and `just stage`
applies them to a copy that only the Binary uses. The version is the one PiG's `go.mod` selects. These patches are plain
diffs, written by hand: `just export-patches` leaves them alone.

## Move to a new PiG

1. Set PiG's `version` and `sum` in `upstream.json` and the version in `.github/actions/setup/action.yml`.
1. Run `just patch`. Where a patch does not apply, resolve it in `.pig/source`, run `git am --continue`, then
   `just export-patches`.

`go mod download -json github.com/Pi-in-Go/PiG@<version>` prints the sum.
