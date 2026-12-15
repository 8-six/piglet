package store

import (
	"os"
	"path/filepath"
)

const (
	dirMode  = 0o700
	fileMode = 0o600
)

// writeDurable replaces dir/name with data so that a crash leaves either the old file or the new one, whole: it writes
// a temporary file in dir, fsyncs it, renames it over name and fsyncs dir. The directory sync is best effort, since
// some file systems refuse it.
func writeDurable(dir, name string, data []byte) error {
	f, err := os.CreateTemp(dir, name+".tmp-*")
	if err != nil {
		return err
	}

	tmp := f.Name()

	err = writeSynced(f, data, fileMode)
	if err != nil {
		_ = os.Remove(tmp) // best-effort cleanup; the file may already be gone

		return err
	}

	err = os.Rename(tmp, filepath.Join(dir, name))
	if err != nil {
		_ = os.Remove(tmp) // best-effort cleanup; the file may already be gone

		return err
	}

	syncDir(dir)

	return nil
}

// writeSynced writes data to f, sets its mode, fsyncs and closes it.
func writeSynced(f *os.File, data []byte, mode os.FileMode) error {
	_, err := f.Write(data)
	if err == nil {
		err = f.Chmod(mode)
	}

	if err == nil {
		err = f.Sync()
	}

	closeErr := f.Close()

	if err != nil {
		return err
	}

	return closeErr
}

func syncDir(dir string) {
	d, err := os.Open(dir) //nolint:gosec // the store's own directory
	if err != nil {
		return
	}

	_ = d.Sync()  // best effort; the data is already written
	_ = d.Close() // nothing to do if close fails after the data is written
}
