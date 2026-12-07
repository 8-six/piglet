package store

import "errors"

// ErrTooLarge is returned for a file over [MaxFileSize].
var ErrTooLarge = errors.New("file too large to checkpoint")

// ErrUnsupportedFile is returned for anything that is not a regular file, such as a directory, a symlink or a device.
var ErrUnsupportedFile = errors.New("unsupported file type")

// ErrOutsideWorkspace is returned for a path that is not inside the workspace, lexically or through a symlink.
var ErrOutsideWorkspace = errors.New("path outside workspace")

// ErrChanged is returned when a file was replaced while the store was reading it.
var ErrChanged = errors.New("file changed while it was read")

// ErrCorrupt is returned for a stored blob that is missing or does not match its hash.
var ErrCorrupt = errors.New("stored content is missing or corrupt")

// ErrIndexInvalid is returned by [Open] for an index that names a bad hash or a path outside the workspace.
var ErrIndexInvalid = errors.New("invalid checkpoint index")

// ErrIncomplete is returned when a turn has a file whose after state could not be recorded, so no restore is safe.
var ErrIncomplete = errors.New("checkpoint has an incomplete after state")

// ErrConflict is returned when files changed since the agent left them; force restores anyway.
var ErrConflict = errors.New("files changed since the agent edited them")

// ErrNothingToUndo is returned when no turn has changes left to restore.
var ErrNothingToUndo = errors.New("nothing to undo")

// ErrNothingToRedo is returned when no undo is left to reapply.
var ErrNothingToRedo = errors.New("nothing to redo")

// ErrUnknownTurn is returned for an id that is not among the turns an undo can restore.
var ErrUnknownTurn = errors.New("no such checkpoint")

// ErrRollback is returned together with the cause when a restore failed and putting back the files it had already
// written failed too; the error names the files left changed.
var ErrRollback = errors.New("rollback failed, files left changed")

// ErrIndexNotSaved is returned when a restore wrote the files but could not save the index; the files were put back.
var ErrIndexNotSaved = errors.New("index not saved, files put back")
