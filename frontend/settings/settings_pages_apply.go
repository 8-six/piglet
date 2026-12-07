package settings

// ApplyField sets the field to v in the page's file; a value equal to the field's default clears the key. A nil v
// clears it.
func ApplyField(p Page, f Field, v any) error {
	doc := LoadDoc(p.File)

	if v != nil && f.equal(v, f.Default) {
		v = nil
	}

	doc.Set(f.Key, v)

	return WriteDoc(p.File, doc)
}
