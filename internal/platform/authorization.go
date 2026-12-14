package platform

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// Action is a single user-visible operation that may need system approval.
type Action string

const (
	ActionScan    Action = "scan"
	ActionImport  Action = "import"
	ActionEdit    Action = "edit"
	ActionMigrate Action = "migrate"
	ActionLink    Action = "link"
	ActionMove    Action = "move"
	ActionDelete  Action = "delete"
)

// Request describes one operation shown to the user before authorization.
type Request struct {
	Action Action
	Path   string
	Target string
	Root   string
	Detail string
}

// Authorizer approves a single operation or reports why it cannot run.
type Authorizer interface {
	Authorize(Request) error
}

var (
	// ErrAuthorizationDenied means the system refused the operation.
	ErrAuthorizationDenied = errors.New("authorization denied")
	// ErrAuthorizationCancelled means the user dismissed the prompt.
	ErrAuthorizationCancelled = errors.New("authorization cancelled")
	// ErrAuthorizationUnavailable means no approval mechanism is available.
	ErrAuthorizationUnavailable = errors.New("authorization unavailable")
)

// BackgroundAuthorizer records that a protected operation needs a foreground retry.
type BackgroundAuthorizer struct{}

var ErrAuthorizationPending = errors.New("authorization pending")

func (BackgroundAuthorizer) Authorize(Request) error { return ErrAuthorizationPending }

// SystemAuthorizer requests approval from the operating system for one
// operation at a time and never for a batch.
type SystemAuthorizer struct{}

// Authorize validates the request, then runs one elevated helper process that
// re-verifies the paths and performs exactly that operation. Reading registered
// directories and writing inside the sync root need no elevation, so those
// actions are approved here after the same path validation.
func (SystemAuthorizer) Authorize(req Request) error {
	switch req.Action {
	case ActionScan, ActionImport, ActionMigrate:
		if req.Path != "" {
			if _, err := CleanAbsolute(req.Path); err != nil {
				return err
			}
		}
		return nil
	case ActionLink, ActionDelete, ActionEdit, ActionMove:
	default:
		return fmt.Errorf("unknown authorization action %q", req.Action)
	}
	if err := CleanAbsoluteRequest(req); err != nil {
		return err
	}
	return elevate(req)
}

// CleanAbsoluteRequest validates the paths an elevated helper will act on.
func CleanAbsoluteRequest(req Request) error {
	switch req.Action {
	case ActionLink, ActionDelete, ActionEdit, ActionMove:
	default:
		return nil
	}
	if _, err := CleanAbsolute(req.Path); err != nil {
		return err
	}
	if req.Action == ActionLink || req.Action == ActionEdit || req.Action == ActionMove {
		if _, err := CleanAbsolute(req.Target); err != nil {
			return err
		}
	}
	if _, err := CleanAbsolute(req.Root); err != nil {
		return fmt.Errorf("authorization requires the sync root: %w", err)
	}
	return nil
}

// HelperRequest is the command line an elevated helper process receives.
type HelperRequest struct {
	Command string
	Path    string
	Target  string
	Root    string
}

// ParseHelperArgs recognizes the single-operation helper command line.
func ParseHelperArgs(args []string) (*HelperRequest, bool, error) {
	if len(args) == 0 || args[0] != "--helper" {
		return nil, false, nil
	}
	req := &HelperRequest{}
	for i := 1; i < len(args); i++ {
		name := args[i]
		value := func() (string, error) {
			if i+1 >= len(args) {
				return "", fmt.Errorf("missing value for %s", name)
			}
			i++
			return args[i], nil
		}
		switch name {
		case "link", "delete", "write", "move":
			if req.Command != "" {
				return nil, true, errors.New("helper accepts one command")
			}
			req.Command = name
		case "--link":
			v, err := value()
			if err != nil {
				return nil, true, err
			}
			req.Path = v
		case "--target":
			v, err := value()
			if err != nil {
				return nil, true, err
			}
			req.Target = v
		case "--root":
			v, err := value()
			if err != nil {
				return nil, true, err
			}
			req.Root = v
		default:
			return nil, true, fmt.Errorf("unknown helper argument %q", name)
		}
	}
	if req.Command == "" {
		return nil, true, errors.New("helper command is required")
	}
	return req, true, nil
}

// RunHelper re-verifies the request in the helper process before touching the
// filesystem, so an elevated helper cannot act on paths the user did not see.
func RunHelper(req *HelperRequest) error {
	if req == nil {
		return errors.New("missing helper request")
	}
	root, err := CleanAbsolute(req.Root)
	if err != nil {
		return err
	}
	switch req.Command {
	case "link":
		link, err := CleanAbsolute(req.Path)
		if err != nil {
			return err
		}
		target, err := CleanAbsolute(req.Target)
		if err != nil {
			return err
		}
		if err := EnsureWithin(root, target); err != nil {
			return err
		}
		if SamePath(root, target) {
			return errors.New("refusing to link the sync root itself")
		}
		parentKind, err := StatKind(filepath.Dir(link))
		if err != nil {
			return err
		}
		if parentKind != KindDir {
			return fmt.Errorf("link parent is not a plain directory: %s", filepath.Dir(link))
		}
		return CreateDirLink(link, target)
	case "delete":
		path, err := CleanAbsolute(req.Path)
		if err != nil {
			return err
		}
		info, err := InspectLink(path)
		if err != nil {
			return err
		}
		switch info.State {
		case LinkMissing:
			return nil
		case LinkHealthy, LinkBroken:
			if info.Resolved != "" {
				if err := EnsureWithin(root, info.Resolved); err != nil {
					return fmt.Errorf("link does not belong to the sync root: %w", err)
				}
			}
			return RemoveDirLink(path)
		case LinkFile:
			if err := EnsureWithin(root, path); err != nil {
				return err
			}
			return os.Remove(path)
		default:
			return fmt.Errorf("refusing to remove a non-link, non-file target: %s", path)
		}
	case "write":
		path, err := CleanAbsolute(req.Path)
		if err != nil {
			return err
		}
		source, err := CleanAbsolute(req.Target)
		if err != nil {
			return err
		}
		if err := EnsureWithin(root, path); err != nil {
			return err
		}
		if err := EnsureWithin(root, source); err != nil {
			return err
		}
		data, err := os.ReadFile(source)
		if err != nil {
			return err
		}
		return Publish(path, data)
	case "move":
		from, err := CleanAbsolute(req.Path)
		if err != nil {
			return err
		}
		to, err := CleanAbsolute(req.Target)
		if err != nil {
			return err
		}
		if err := EnsureWithin(root, from); err != nil {
			return err
		}
		if err := EnsureWithin(root, to); err != nil {
			return err
		}
		if !SamePath(filepath.Dir(from), filepath.Dir(to)) {
			return errors.New("helper move accepts only siblings in one parent")
		}
		if _, err := os.Lstat(to); err == nil {
			return fmt.Errorf("move destination already exists: %s", to)
		}
		return os.Rename(from, to)
	default:
		return fmt.Errorf("unsupported helper command %q", req.Command)
	}
}

// HelperExitCode maps a helper outcome to the process exit status.
func HelperExitCode(err error) int {
	switch {
	case err == nil:
		return 0
	case errors.Is(err, ErrAuthorizationCancelled):
		return 3
	case errors.Is(err, ErrAuthorizationDenied), PermissionDenied(err):
		return 2
	default:
		return 1
	}
}

func helperArgs(req Request, exe string) []string {
	args := []string{exe, "--helper"}
	switch req.Action {
	case ActionLink:
		args = append(args, "link", "--link", req.Path, "--target", req.Target, "--root", req.Root)
	case ActionEdit:
		args = append(args, "write", "--link", req.Path, "--target", req.Target, "--root", req.Root)
	case ActionMove:
		args = append(args, "move", "--link", req.Path, "--target", req.Target, "--root", req.Root)
	default:
		args = append(args, "delete", "--link", req.Path, "--root", req.Root)
	}
	return args
}

func executablePath() (string, error) {
	exe, err := os.Executable()
	if err != nil {
		return "", err
	}
	return exe, nil
}

func detailOr(req Request) string {
	if strings.TrimSpace(req.Detail) != "" {
		return req.Detail
	}
	return string(req.Action)
}
