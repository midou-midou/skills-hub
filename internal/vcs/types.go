package vcs

import "fmt"

// Kind identifies the version control system at the selected source.
type Kind string

const (
	Plain Kind = "plain"
	Git   Kind = "git"
	SVN   Kind = "svn"
)

// Code describes why a repository operation could not complete.
type Code string

const (
	ToolMissing      Code = "tool_missing"
	NoRemote         Code = "no_remote"
	NetworkOrTimeout Code = "network_or_timeout"
	AuthFailed       Code = "auth_failed"
	LocalConflict    Code = "local_conflict"
	CommandFailed    Code = "command_failed"
)

// Error preserves the repository operation and underlying failure.
type Error struct {
	Code Code
	Op   string
	Err  error
}

func (e *Error) Error() string { return fmt.Sprintf("%s: %s: %v", e.Op, e.Code, e.Err) }
func (e *Error) Unwrap() error { return e.Err }
