package vcs

import (
	"context"
	"errors"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestGitCheckIsReadOnlyAndUpdateProtectsChanges(t *testing.T) {
	git, err := exec.LookPath("git")
	if err != nil {
		t.Skip("git unavailable")
	}
	root := t.TempDir()
	run := func(dir string, args ...string) string {
		t.Helper()
		args = append([]string{"-c", "user.name=Skills Test", "-c", "user.email=skills@example.invalid", "-c", "commit.gpgsign=false"}, args...)
		cmd := exec.Command(git, args...)
		cmd.Dir = dir
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v: %s", args, err, out)
		}
		return string(out)
	}
	write := func(dir, value string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, "SKILL.md"), []byte(value), 0600); err != nil {
			t.Fatal(err)
		}
	}
	bare, publisher, consumer := filepath.Join(root, "bare"), filepath.Join(root, "publisher"), filepath.Join(root, "consumer")
	run(root, "init", "--bare", "--initial-branch=main", bare)
	run(root, "clone", bare, publisher)
	write(publisher, "first")
	run(publisher, "add", "SKILL.md")
	run(publisher, "commit", "-m", "initial")
	run(publisher, "push", "origin", "main")
	run(root, "clone", bare, consumer)
	repo := Detect(consumer)
	if repo.Kind != Git {
		t.Fatalf("wrong type: %+v", repo)
	}
	write(publisher, "second")
	run(publisher, "commit", "-am", "update")
	run(publisher, "push", "origin", "main")
	before := run(consumer, "rev-parse", "refs/remotes/origin/main")
	ctx := context.Background()
	if changed, err := repo.Check(ctx); err != nil || !changed {
		t.Fatalf("expected remote changes: %v, %v", changed, err)
	}
	if after := run(consumer, "rev-parse", "refs/remotes/origin/main"); before != after {
		t.Fatal("read-only check modified the tracking ref")
	}
	write(consumer, "local change")
	var failure *Error
	if err := repo.Update(ctx); !errors.As(err, &failure) || failure.Code != LocalConflict {
		t.Fatalf("expected local conflict, got %v", err)
	}
	write(consumer, "first")
	if err := repo.Update(ctx); err != nil {
		t.Fatal(err)
	}
	if changed, err := repo.Check(ctx); err != nil || changed {
		t.Fatalf("expected equality after update: %v, %v", changed, err)
	}
}

func TestSVNCheckAndUpdateAgainstLocalRepository(t *testing.T) {
	svn, err := exec.LookPath("svn")
	if err != nil {
		t.Skip("svn unavailable")
	}
	svnadmin, err := exec.LookPath("svnadmin")
	if err != nil {
		t.Skip("svnadmin unavailable")
	}
	root := t.TempDir()
	run := func(dir, tool string, args ...string) {
		t.Helper()
		cmd := exec.Command(tool, args...)
		cmd.Dir = dir
		if output, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("%s %v: %v: %s", tool, args, err, output)
		}
	}
	remote := filepath.Join(root, "remote")
	first, second := filepath.Join(root, "first"), filepath.Join(root, "second")
	run(root, svnadmin, "create", remote)
	remotePath := filepath.ToSlash(remote)
	if !strings.HasPrefix(remotePath, "/") {
		remotePath = "/" + remotePath
	}
	repositoryURL := (&url.URL{Scheme: "file", Path: remotePath}).String()
	run(root, svn, "checkout", "--non-interactive", repositoryURL, first)
	run(root, svn, "checkout", "--non-interactive", repositoryURL, second)
	file := filepath.Join(first, "SKILL.md")
	if err := os.WriteFile(file, []byte("new skill"), 0600); err != nil {
		t.Fatal(err)
	}
	run(first, svn, "add", "SKILL.md")
	run(first, svn, "commit", "-m", "add skill", "--non-interactive")
	repo := Detect(second)
	if repo.Kind != SVN {
		t.Fatalf("wrong type: %+v", repo)
	}
	ctx := context.Background()
	if changed, err := repo.Check(ctx); err != nil || !changed {
		t.Fatalf("expected remote changes: %v, %v", changed, err)
	}
	destination := filepath.Join(second, "SKILL.md")
	if _, err := os.Stat(destination); !os.IsNotExist(err) {
		t.Fatalf("read-only check changed working copy: %v", err)
	}
	if err := repo.Update(ctx); err != nil {
		t.Fatal(err)
	}
	if data, err := os.ReadFile(destination); err != nil || string(data) != "new skill" {
		t.Fatalf("expected committed content: %q, %v", data, err)
	}
}

func TestCheckClassifiesMissingGitTool(t *testing.T) {
	root := t.TempDir()
	t.Setenv("PATH", root)
	_, err := (Repository{Kind: Git, Root: root}).Check(context.Background())
	var failure *Error
	if !errors.As(err, &failure) || failure.Code != ToolMissing {
		t.Fatalf("expected missing tool error, got %v", err)
	}
}
