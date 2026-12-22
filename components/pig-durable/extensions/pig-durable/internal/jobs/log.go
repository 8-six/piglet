package jobs

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"syscall"

	"github.com/8-six/piglin/extensions/pig-kit/rowtext"
)

const (
	logCap         = 64 << 20
	privateDirMode = 0o700
	privateLogMode = 0o600
)

var (
	errUnsafeLog       = errors.New("log is not a regular file owned by the current user")
	errUnsafeDirectory = errors.New("log directory must be owned by the current user and have mode 0700")
)

type limitedWriter struct {
	mu         sync.Mutex
	file       *os.File
	remaining  int
	tail       []byte
	truncated  bool
	tailOffset int64
}

const (
	retainedTail     = 32 << 10
	retainedHead     = 1 << 20
	truncationMarker = "\n" + rowtext.GlyphEllipsis + " output truncated " + rowtext.GlyphEllipsis + "\n"
)

func (w *limitedWriter) Write(p []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()

	n := len(p)

	w.tail = append(w.tail, p...)
	if len(w.tail) > retainedTail {
		w.tail = append([]byte(nil), w.tail[len(w.tail)-retainedTail:]...)
	}

	if !w.truncated && n <= w.remaining {
		written, err := w.file.Write(p)
		w.remaining -= written

		return written, err
	}

	if !w.truncated {
		w.truncated = true

		head := min(int64(retainedHead), int64(logCap-w.remaining))

		err := w.file.Truncate(head)
		if err != nil {
			return 0, err
		}

		_, err = w.file.Seek(head, io.SeekStart)
		if err != nil {
			return 0, err
		}

		_, err = w.file.WriteString(truncationMarker)
		if err != nil {
			return 0, err
		}

		w.tailOffset = head + int64(len(truncationMarker))
	}

	_, err := w.file.WriteAt(w.tail, w.tailOffset)
	if err != nil {
		return 0, err
	}

	err = w.file.Truncate(w.tailOffset + int64(len(w.tail)))
	if err != nil {
		return 0, err
	}

	return n, nil
}

// Tail returns at most n bytes of a job's output, with a marker when earlier output was omitted.
func Tail(path string, n int64) (string, error) {
	fd, err := syscall.Open(path, syscall.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_CLOEXEC|syscall.O_NONBLOCK, 0)
	if err != nil {
		return "", fmt.Errorf("open log: %w", err)
	}

	f := os.NewFile(uintptr(fd), path)
	defer func() { _ = f.Close() }()

	info, err := f.Stat()
	if err != nil {
		return "", fmt.Errorf("stat log: %w", err)
	}

	stat, ok := info.Sys().(*syscall.Stat_t)
	if !ok || !info.Mode().IsRegular() || int(stat.Uid) != os.Getuid() {
		return "", errUnsafeLog
	}

	start := max(info.Size()-n, 0)

	buf := make([]byte, info.Size()-start)

	_, err = f.ReadAt(buf, start)
	if err != nil && !errors.Is(err, io.EOF) {
		return "", fmt.Errorf("read log: %w", err)
	}

	if start == 0 {
		return string(buf), nil
	}

	text := string(buf)
	if i := strings.IndexByte(text, '\n'); i >= 0 {
		text = text[i+1:]
	}

	return fmt.Sprintf("[... %d earlier bytes in the log]\n%s", start, text), nil
}

// createLog walks the absolute path with O_NOFOLLOW, including every existing directory component.
func createLog(dir, name string) (*os.File, error) {
	abs, err := filepath.Abs(dir)
	if err != nil {
		return nil, fmt.Errorf("resolve log directory: %w", err)
	}

	fd, err := syscall.Open("/", syscall.O_RDONLY|syscall.O_DIRECTORY|syscall.O_CLOEXEC, 0)
	if err != nil {
		return nil, fmt.Errorf("open root: %w", err)
	}

	defer func() { _ = syscall.Close(fd) }()

	for part := range strings.SplitSeq(strings.TrimPrefix(abs, "/"), "/") {
		if part == "" {
			continue
		}

		flags := syscall.O_RDONLY | syscall.O_DIRECTORY | syscall.O_NOFOLLOW | syscall.O_CLOEXEC

		next, openErr := syscall.Openat(fd, part, flags, 0)
		if errors.Is(openErr, syscall.ENOENT) {
			mkdirErr := syscall.Mkdirat(fd, part, privateDirMode)
			if mkdirErr != nil && !errors.Is(mkdirErr, syscall.EEXIST) {
				return nil, fmt.Errorf("create log directory: %w", mkdirErr)
			}

			next, openErr = syscall.Openat(fd, part, flags, 0)
		}

		if openErr != nil {
			return nil, fmt.Errorf("open log directory: %w", openErr)
		}

		_ = syscall.Close(fd) // nothing to do if closing a descriptor fails
		fd = next
	}

	err = checkDirectory(fd)
	if err != nil {
		return nil, err
	}

	flags := syscall.O_CREAT | syscall.O_EXCL | syscall.O_WRONLY | syscall.O_NOFOLLOW | syscall.O_CLOEXEC

	logFD, err := syscall.Openat(fd, name, flags, privateLogMode)
	if err != nil {
		return nil, fmt.Errorf("create log: %w", err)
	}

	return os.NewFile(uintptr(logFD), name), nil
}

func checkDirectory(fd int) error {
	var stat syscall.Stat_t

	err := syscall.Fstat(fd, &stat)
	if err != nil {
		return fmt.Errorf("stat log directory: %w", err)
	}

	if int(stat.Uid) != os.Getuid() || stat.Mode&0o7777 != privateDirMode {
		return errUnsafeDirectory
	}

	return nil
}
