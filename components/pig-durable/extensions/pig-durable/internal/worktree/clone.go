package worktree

import (
	"errors"
	"io"
	"os"
	"sync/atomic"

	"golang.org/x/sys/unix"
)

// cloner clones files copy-on-write and remembers when the filesystem refuses, so later files are copied without trying
// again.
type cloner struct {
	// unsupported is set once the filesystem refused a clone.
	unsupported atomic.Bool
}

// newCloner is a cloner that has not been refused yet.
func newCloner() *cloner { return &cloner{} }

// clone copies src to dst copy-on-write when it can, else byte by byte, and returns the method used.
func (c *cloner) clone(src, dst string, perm os.FileMode) (string, error) {
	if !c.unsupported.Load() {
		method, ok, err := cloneFile(src, dst, perm)
		if err != nil {
			return "", err
		}

		if ok {
			return method, nil
		}

		c.unsupported.Store(true)
	}

	return "copy", copyFile(src, dst, perm)
}

// copyFile is the fallback: a plain byte copy.
func copyFile(src, dst string, perm os.FileMode) error {
	in, err := os.Open(src) //nolint:gosec // The source is a path selected from the working tree.
	if err != nil {
		return err
	}

	defer func() { _ = in.Close() }()

	//nolint:gosec // Destination is the worktree copy.
	out, err := os.OpenFile(dst, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, perm)
	if err != nil {
		return err
	}

	_, err = io.Copy(out, in)
	if err != nil {
		_ = out.Close() // nothing to do if close fails after the data is written

		return err
	}

	return out.Close()
}

// cloneFile shares src's blocks with dst through FICLONE (btrfs, XFS, bcachefs, overlay on those).
func cloneFile(src, dst string, perm os.FileMode) (method string, ok bool, err error) {
	in, err := os.Open(src) //nolint:gosec // The source is a path selected from the working tree.
	if err != nil {
		return "", false, err
	}

	defer func() { _ = in.Close() }()

	//nolint:gosec // Destination is the worktree copy.
	out, err := os.OpenFile(dst, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, perm)
	if err != nil {
		return "", false, err
	}

	cloneErr := unix.IoctlFileClone(int(out.Fd()), int(in.Fd()))
	closeErr := out.Close()

	if cloneErr != nil {
		_ = os.Remove(dst) // best-effort cleanup; the file may already be gone

		if unsupported(cloneErr) {
			return "", false, nil
		}

		return "", false, cloneErr
	}

	return "reflink", true, closeErr
}

// unsupported reports whether err means the filesystem cannot clone files.
func unsupported(err error) bool {
	return errors.Is(err, unix.EOPNOTSUPP) || errors.Is(err, unix.ENOTSUP) || errors.Is(err, unix.EXDEV) ||
		errors.Is(err, unix.EINVAL) || errors.Is(err, unix.ENOTTY) || errors.Is(err, unix.ENOSYS) ||
		errors.Is(err, unix.EPERM)
}
