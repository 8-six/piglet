# crush-base24

Every Base24 scheme of tinted-theming/schemes as a PiG theme, with contrast kept readable.

It is one Package of the [pig-crush Piglet](../../README.md) and installs on its own too:

```sh
pig install ./components/crush-base24
```

The Package builds against [`crush-shared`](../crush-shared/README.md), which sits beside it in a checkout.

## Base24 themes

The `crush-base24` extension turns every scheme of [tinted-theming/schemes](https://github.com/tinted-theming/schemes)
(`base24/`, branch `spec-0.11`, copied as plain files into `extensions/crush-base24/schemes` with its `LICENSE`) into a
PiG theme with the id `base24-<file name>`, plus `pig-crush-dark`, PiG's built-in dark theme as a Base24 scheme. To take
newer schemes, copy the upstream `base24/` files over the folder. The YAML is embedded in the binary; on start the
extension writes the theme JSON files and an `index.json` into `<agent dir>/pig-crush/themes/` and hands the files to
PiG, so `{"theme": "base24-catppuccin-mocha"}` in PiG's `settings.json` works (a first run applies it a moment after the
start, because PiG reads the setting before any extension runs). In `/settings`, Theme lists automatic, system, dark and
light first, then the Base24 themes by scheme name with the author and a swatch on the right.

Mapping (base24 slot, Crush role, PiG tokens; the table lives in `extensions/crush-base24/extension.go`): base05 is
`fgBase` (`text`), base04 `fgSubtle` (`muted`, comments), base04 and base03 mixed `fgMoreSubtle` (`dim`), base03
`fgMostSubtle` and the separator, base00 `bgBase` (`pageBg`), base01 `bgLeastVisible` (`cardBg`, code blocks), base02
`bgLessVisible` (`toolPendingBg`), base03 or base02 `bgMostVisible` (`selectedBg`), base0E `primary` (`accent`), base0D
`secondary` (`border`), base0B success, base08 error, base0A warning, base0C info (`mdLink`), base14, base12 and base15
the diff and thinking variants, base09 numbers. The tinted tones of the tool cards and highlights are base00 mixed with
the status colour. Text, muted and accent colours that would read below 4.5:1 and 3:1 on base00 are moved toward black
or white until they do, so no scheme gives unreadable text.
