// Package worktree gives a subagent its own git worktree holding a copy of the current working tree: tracked files as
// they are now, uncommitted changes and untracked files included, ignored files left out. Files are cloned
// copy-on-write where the filesystem supports it (reflink) and copied otherwise. Worktrees live in `<git common
// dir>/crush-agents/worktrees/<id>`, on the repository's filesystem, and are never pushed, merged or removed without
// being asked.
package worktree

// Worktree describes one created worktree.
type Worktree struct {
	ID string
	// Path is the worktree root; Dir is the directory matching the caller's working directory inside it.
	Path string
	// Dir is the caller's working directory inside the worktree.
	Dir string
	// Branch is the new branch, `crush-agents/<id>`; Base the commit it starts from.
	Branch string
	// Base is the commit the branch starts from.
	Base string
	// Repo is the main checkout's root.
	Repo string
	// Method is how files were populated: "reflink", "copy" or a mix such as "reflink+copy".
	Method string
	// Files counts the files populated.
	Files int
}

// BranchPrefix names the branches of subagent worktrees.
const BranchPrefix = "crush-agents/"
