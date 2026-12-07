package settings

import (
	"os"
	"time"
)

// PageReader loads files again only when their time or size changed. The zero value is ready.
type PageReader struct {
	seen map[string]seenFile
}

type seenFile struct {
	modTime time.Time
	size    int64
	doc     Doc
}

// Read is the document at path.
func (r *PageReader) Read(path string) Doc {
	info, err := os.Stat(path)
	if err != nil {
		delete(r.seen, path)

		return Doc{}
	}

	if s, ok := r.seen[path]; ok && s.modTime.Equal(info.ModTime()) && s.size == info.Size() {
		return s.doc
	}

	if r.seen == nil {
		r.seen = map[string]seenFile{}
	}

	doc := LoadDoc(path)
	r.seen[path] = seenFile{modTime: info.ModTime(), size: info.Size(), doc: doc}

	return doc
}
