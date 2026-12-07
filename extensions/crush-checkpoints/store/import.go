package store

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
)

// Import copies the checkpoints of pigpen's pig-checkpoints store in src into dst when dst has none yet, and reports
// whether it did. Both stores keep an index.json and content blobs named by their SHA-256, and this store's index reads
// pigpen's as is (its file modes are missing, so a restore uses the default mode). src is left as it was, so pigpen
// keeps working; a session whose store already exists here is never touched.
func Import(dst, src string) (bool, error) {
	if exists(filepath.Join(dst, indexFile)) || !exists(filepath.Join(src, indexFile)) {
		return false, nil
	}

	_, err := loadIndex(src)
	if err != nil {
		return false, fmt.Errorf("import %s: %w", src, err)
	}

	blobs, err := os.ReadDir(filepath.Join(src, blobDir))
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return false, fmt.Errorf("import %s: %w", src, err)
	}

	err = os.MkdirAll(filepath.Join(dst, blobDir), dirMode)
	if err != nil {
		return false, fmt.Errorf("import into %s: %w", dst, err)
	}

	for _, blob := range blobs {
		if !blob.Type().IsRegular() {
			continue
		}

		err = copyFile(filepath.Join(dst, blobDir, blob.Name()), filepath.Join(src, blobDir, blob.Name()))
		if err != nil {
			return false, fmt.Errorf("import %s: %w", src, err)
		}
	}

	// The index goes last, so an import cut short leaves no index and runs again on the next open.
	err = copyFile(filepath.Join(dst, indexFile), filepath.Join(src, indexFile))
	if err != nil {
		return false, fmt.Errorf("import %s: %w", src, err)
	}

	return true, nil
}

// blobDir is the directory of a store that holds the content blobs.
const blobDir = "blobs"

func exists(path string) bool {
	_, err := os.Stat(path)

	return err == nil
}

// copyFile writes the content of src to dst with the store's file mode.
func copyFile(dst, src string) error {
	data, err := os.ReadFile(src) //nolint:gosec // a file of the user's own pigpen store
	if err != nil {
		return fmt.Errorf("read %s: %w", src, err)
	}

	// dst is inside the store directory, named by a blob or the index.
	err = os.WriteFile(dst, data, fileMode) //nolint:gosec // see above
	if err != nil {
		return fmt.Errorf("write %s: %w", dst, err)
	}

	return nil
}
