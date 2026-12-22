# pig-kit

Go toolkit of the truffle extensions: row text, Crush cards, the report overlay, the settings page and typed reads of
loose JSON. No extension of its own.

It is a Go library, not an extension: the other components import it through a `replace` to `../../../pig-kit`, so it
ships beside them.
