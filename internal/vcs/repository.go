package vcs

import (
	"context"
	"encoding/xml"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

type Repository struct {
	Kind Kind
	Root string
}

// Detect recognizes working trees from their administrative markers, even
// when the corresponding command is absent.
func Detect(source string) Repository {
	for dir := filepath.Clean(source); ; dir = filepath.Dir(dir) {
		for _, marker := range []struct {
			name string
			kind Kind
		}{{".git", Git}, {".svn", SVN}} {
			if _, err := os.Lstat(filepath.Join(dir, marker.name)); err == nil {
				repo := Repository{Kind: marker.kind, Root: dir}
				ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
				var root string
				var err error
				if repo.Kind == Git {
					root, err = repo.run(ctx, "rev-parse", "--show-toplevel")
				} else {
					root, err = repo.run(ctx, "info", "--show-item", "wc-root", "--non-interactive")
				}
				cancel()
				if err == nil && filepath.IsAbs(root) {
					repo.Root = filepath.Clean(root)
				}
				return repo
			}
		}
		if parent := filepath.Dir(dir); parent == dir {
			return Repository{Kind: Plain, Root: source}
		}
	}
}

func (r Repository) run(ctx context.Context, args ...string) (string, error) {
	command := exec.CommandContext(ctx, string(r.Kind), args...)
	command.Dir = r.Root
	for _, setting := range os.Environ() {
		name, _, _ := strings.Cut(setting, "=")
		switch strings.ToUpper(name) {
		case "GIT_DIR", "GIT_WORK_TREE", "GIT_INDEX_FILE", "GIT_COMMON_DIR":
			continue
		}
		command.Env = append(command.Env, setting)
	}
	command.Env = append(command.Env, "GIT_TERMINAL_PROMPT=0", "GIT_OPTIONAL_LOCKS=0", "LC_ALL=C")
	output, err := command.CombinedOutput()
	message := strings.TrimSpace(string(output))
	if err == nil {
		return message, nil
	}
	code := CommandFailed
	var unavailable *exec.Error
	lower := strings.ToLower(message)
	switch {
	case errors.As(err, &unavailable):
		code = ToolMissing
	case contains(lower, "authentication", "permission denied", "authorization failed", "could not read username"):
		code = AuthFailed
	case ctx.Err() != nil || contains(lower, "could not resolve", "connection refused", "unable to connect", "timed out", "e170013"):
		code = NetworkOrTimeout
	case contains(lower, "no upstream", "no such remote", "no tracking information"):
		code = NoRemote
	case contains(lower, "not possible to fast-forward", "working copy locked", "local changes", "conflict"):
		code = LocalConflict
	}
	if message != "" {
		err = errors.New(message)
	}
	return "", &Error{Code: code, Op: args[0], Err: err}
}

func contains(text string, values ...string) bool {
	for _, value := range values {
		if strings.Contains(text, value) {
			return true
		}
	}
	return false
}

func (r Repository) upstream(ctx context.Context) (remote, ref string, err error) {
	branch, err := r.run(ctx, "symbolic-ref", "--quiet", "--short", "HEAD")
	if err != nil || branch == "" {
		return "", "", &Error{Code: NoRemote, Op: "upstream", Err: errors.New("no tracking branch")}
	}
	remote, err = r.run(ctx, "config", "--get", "branch."+branch+".remote")
	if err != nil || remote == "" {
		return "", "", &Error{Code: NoRemote, Op: "upstream", Err: errors.New("no configured remote")}
	}
	ref, err = r.run(ctx, "config", "--get", "branch."+branch+".merge")
	if err != nil || !strings.HasPrefix(ref, "refs/heads/") {
		return "", "", &Error{Code: NoRemote, Op: "upstream", Err: errors.New("no configured remote branch")}
	}
	return remote, ref, nil
}

// Check compares the local working copy against the remote without fetching.
func (r Repository) Check(parent context.Context) (bool, error) {
	ctx, cancel := context.WithTimeout(parent, 30*time.Second)
	defer cancel()
	switch r.Kind {
	case Git:
		local, err := r.run(ctx, "rev-parse", "HEAD")
		if err != nil {
			return false, err
		}
		remote, ref, err := r.upstream(ctx)
		if err != nil {
			return false, err
		}
		advertisement, err := r.run(ctx, "ls-remote", "--refs", "--", remote, ref)
		if err != nil {
			return false, err
		}
		fields := strings.Fields(advertisement)
		if len(fields) < 2 || fields[1] != ref {
			return false, &Error{Code: NoRemote, Op: "ls-remote", Err: errors.New("remote branch not found")}
		}
		if fields[0] == local {
			return false, nil
		}
		// If the advertised commit is already an ancestor, the local
		// branch is ahead and has no remote change to pull.
		_, err = r.run(ctx, "merge-base", "--is-ancestor", fields[0], local)
		return err != nil, nil
	case SVN:
		output, err := r.run(ctx, "status", "-u", "--xml", "--non-interactive")
		if err != nil {
			return false, err
		}
		var status struct {
			Entries []struct {
				Remote struct {
					Item  string `xml:"item,attr"`
					Props string `xml:"props,attr"`
				} `xml:"repos-status"`
			} `xml:"target>entry"`
		}
		if err := xml.Unmarshal([]byte(output), &status); err != nil {
			return false, &Error{Code: CommandFailed, Op: "status", Err: err}
		}
		for _, entry := range status.Entries {
			if entry.Remote.Item != "" && entry.Remote.Item != "none" || entry.Remote.Props == "modified" {
				return true, nil
			}
		}
	}
	return false, nil
}

// Update applies a user-requested update only to a clean working copy.
func (r Repository) Update(parent context.Context) error {
	ctx, cancel := context.WithTimeout(parent, 120*time.Second)
	defer cancel()
	switch r.Kind {
	case Git:
		status, err := r.run(ctx, "status", "--porcelain", "--untracked-files=all")
		if err != nil {
			return err
		}
		if status != "" {
			return &Error{Code: LocalConflict, Op: "update", Err: errors.New("working tree has local changes")}
		}
		remote, ref, err := r.upstream(ctx)
		if err != nil {
			return err
		}
		_, err = r.run(ctx, "pull", "--ff-only", "--", remote, ref)
		return err
	case SVN:
		status, err := r.run(ctx, "status", "--non-interactive")
		if err != nil {
			return err
		}
		if status != "" {
			return &Error{Code: LocalConflict, Op: "update", Err: errors.New("working copy has local changes or locks")}
		}
		_, err = r.run(ctx, "update", "--non-interactive", "--accept", "postpone")
		return err
	default:
		return &Error{Code: NoRemote, Op: "update", Err: errors.New("plain directory")}
	}
}

// Status returns a concise working-tree status summary for Git or SVN repositories.
func (r Repository) Status(ctx context.Context) (string, error) {
	switch r.Kind {
	case Git:
		return r.run(ctx, "status", "--short", "--branch")
	case SVN:
		return r.run(ctx, "status", "--non-interactive")
	default:
		return "", nil
	}
}
