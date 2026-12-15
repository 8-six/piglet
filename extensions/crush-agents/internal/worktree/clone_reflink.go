package worktree

import (
	"errors"
	"os"

	"golang.org/x/sys/unix"
)

// cloneFile shares src's blocks with dst through FICLONE (btrfs, XFS, bcachefs, overlay on those). ok is false when the
// filesystem cannot, and dst is then left absent.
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
