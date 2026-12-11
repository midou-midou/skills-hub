package platform

import (
	"path/filepath"
	"testing"
)

func TestParseHelperArgs(t *testing.T) {
	request, isHelper, err := ParseHelperArgs([]string{
		"--helper", "link", "--link", `C:\target\skills\alpha`, "--target", `C:\root\alpha`, "--root", `C:\root`,
	})
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if !isHelper || request.Command != "link" {
		t.Fatalf("unexpected request: %+v", request)
	}
	if request.Path == "" || request.Target == "" || request.Root == "" {
		t.Fatalf("paths not parsed: %+v", request)
	}
	if _, isHelper, err := ParseHelperArgs([]string{"--helper", "link", "--bogus", "x"}); !isHelper || err == nil {
		t.Fatalf("unknown argument should fail")
	}
	if _, isHelper, _ := ParseHelperArgs([]string{"--other"}); isHelper {
		t.Fatalf("ordinary arguments should not be treated as helper mode")
	}
}

func TestSystemAuthorizerApprovesSyncRootActions(t *testing.T) {
	dir := t.TempDir()
	auth := SystemAuthorizer{}
	for _, action := range []Action{ActionScan, ActionImport, ActionMigrate} {
		if err := auth.Authorize(Request{Action: action, Path: dir}); err != nil {
			t.Fatalf("%s should not need elevation: %v", action, err)
		}
	}
	if err := auth.Authorize(Request{Action: "unknown", Path: dir}); err == nil {
		t.Fatalf("unknown action should be refused")
	}
}

func TestInspectLinkStates(t *testing.T) {
	root := t.TempDir()
	dir := t.TempDir()
	link := filepath.Join(root, "link")
	if err := CreateDirLink(link, dir); err != nil {
		t.Skipf("directory links unavailable: %v", err)
	}
	info, err := InspectLink(link)
	if err != nil {
		t.Fatalf("inspect: %v", err)
	}
	if info.State != LinkHealthy || !info.IsDir {
		t.Fatalf("unexpected link state: %+v", info)
	}
	if err := RemoveDirLink(link); err != nil {
		t.Fatalf("remove: %v", err)
	}
	info, _ = InspectLink(link)
	if info.State != LinkMissing {
		t.Fatalf("link should be missing: %+v", info)
	}
}
