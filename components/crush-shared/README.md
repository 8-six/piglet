# crush-shared

Go library shared by the pig-crush extensions: row text, Crush cards, the settings page and typed reads of loose JSON.
No extension of its own.

It is a Go library, not an extension: the other components import it through a `replace` to `../../../crush-shared`, so
it ships beside them.
