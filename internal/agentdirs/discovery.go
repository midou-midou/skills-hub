package agentdirs

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"skills-hub/internal/platform"
	"skills-hub/internal/skills"
)

// SkillEntry is one discovered skill directory.
type SkillEntry struct {
	Name        string
	Description string
	Dir         string
	Agent       string
	Scope       skills.Scope
	ProjectID   string
	Discovery   skills.Discovery
	ReadOnly    bool
	ViaLink     bool
}

// Skipped records a path that was reported and left alone.
type Skipped struct {
	Path   string
	Reason string
}

// DirectoryReport is the result of scanning one registered directory.
type DirectoryReport struct {
	Directory skills.AgentDirectory
	Path      string
	Available bool
	ReadOnly  bool
	Error     string
	Skills    []SkillEntry
	Skipped   []Skipped
}

// Report is the result of one scan.
type Report struct {
	Directories []DirectoryReport
	ScannedAt   time.Time
}

// Total counts discovered skills across all directories.
func (r Report) Total() int {
	total := 0
	for _, dir := range r.Directories {
		total += len(dir.Skills)
	}
	return total
}

// Errors counts unavailable directories.
func (r Report) Errors() int {
	count := 0
	for _, dir := range r.Directories {
		if !dir.Available {
			count++
		}
	}
	return count
}

// Scan reads every registered directory, continuing past unreadable ones.
func Scan(dirs []skills.AgentDirectory) Report {
	report := Report{ScannedAt: time.Now()}
	for _, dir := range dirs {
		report.Directories = append(report.Directories, ScanDirectory(dir))
	}
	return report
}

// ScanDirectory reads one registered directory.
func ScanDirectory(dir skills.AgentDirectory) DirectoryReport {
	report := DirectoryReport{Directory: dir, Path: dir.Path, ReadOnly: dir.ReadOnly}
	info, err := os.Stat(dir.Path)
	if errors.Is(err, os.ErrNotExist) {
		report.Error = "directory does not exist"
		return report
	}
	if err != nil {
		report.Error = err.Error()
		return report
	}
	if !info.IsDir() {
		report.Error = "path is not a directory"
		return report
	}
	entries, err := os.ReadDir(dir.Path)
	if err != nil {
		report.Error = err.Error()
		return report
	}
	report.Available = true
	report.ReadOnly = dir.ReadOnly || readOnly(info)
	for _, entry := range entries {
		name := entry.Name()
		if strings.HasPrefix(name, ".") {
			continue
		}
		path := filepath.Join(dir.Path, name)
		skill, skipped, ok := inspectEntry(dir, path, name)
		if skipped != nil {
			report.Skipped = append(report.Skipped, *skipped)
			continue
		}
		if !ok {
			continue
		}
		report.Skills = append(report.Skills, skill)
	}
	sort.Slice(report.Skills, func(i, j int) bool {
		return report.Skills[i].Name < report.Skills[j].Name
	})
	return report
}

func inspectEntry(dir skills.AgentDirectory, path, name string) (SkillEntry, *Skipped, bool) {
	kind, err := platform.StatKind(path)
	if err != nil {
		return SkillEntry{}, &Skipped{Path: path, Reason: err.Error()}, false
	}
	viaLink := false
	switch kind {
	case platform.KindLink:
		info, err := platform.InspectLink(path)
		if err != nil || info.State != platform.LinkHealthy || !info.IsDir {
			return SkillEntry{}, &Skipped{Path: path, Reason: "broken or non-directory link"}, false
		}
		if !platform.Within(dir.Path, info.Resolved) {
			return SkillEntry{}, &Skipped{Path: path, Reason: "link points outside the registered directory"}, false
		}
		viaLink = true
	case platform.KindDir:
	default:
		return SkillEntry{}, nil, false
	}
	skill, err := readEntry(dir, path, name)
	if err != nil {
		return SkillEntry{}, &Skipped{Path: path, Reason: err.Error()}, false
	}
	skill.ViaLink = viaLink
	return skill, nil, true
}

func readEntry(dir skills.AgentDirectory, path, name string) (SkillEntry, error) {
	if _, err := os.Stat(filepath.Join(path, skills.SkillFileName)); err != nil {
		return SkillEntry{}, fmt.Errorf("missing %s", skills.SkillFileName)
	}
	metaName, description, _, err := skills.ReadSkillMetadata(path)
	if err != nil {
		return SkillEntry{}, err
	}
	display := name
	if metaName != "" && skills.ValidateName(metaName) == nil {
		display = metaName
	}
	return SkillEntry{
		Name:        display,
		Description: description,
		Dir:         path,
		Agent:       dir.Agent,
		Scope:       dir.Scope,
		ProjectID:   dir.ProjectID,
		Discovery:   dir.Discovery,
		ReadOnly:    dir.ReadOnly,
	}, nil
}

// ScanSource reads a user-chosen source that is either one skill directory or a
// container of skill directories.
func ScanSource(path string) ([]SkillEntry, []Skipped, error) {
	absolute, err := platform.CleanAbsolute(path)
	if err != nil {
		return nil, nil, err
	}
	info, err := os.Stat(absolute)
	if err != nil {
		return nil, nil, err
	}
	if !info.IsDir() {
		return nil, nil, errors.New("source is not a directory")
	}
	dir := skills.AgentDirectory{Agent: "local", Scope: skills.UserScope, Path: absolute, Discovery: skills.DiscoveryCustom}
	if _, err := os.Stat(filepath.Join(absolute, skills.SkillFileName)); err == nil {
		entry, err := readEntry(dir, absolute, filepath.Base(absolute))
		if err != nil {
			return nil, nil, err
		}
		return []SkillEntry{entry}, nil, nil
	}
	report := ScanDirectory(dir)
	if !report.Available {
		return nil, nil, errors.New(report.Error)
	}
	return report.Skills, report.Skipped, nil
}

func readOnly(info os.FileInfo) bool {
	if os.PathSeparator == '\\' {
		return false
	}
	return info.Mode().Perm()&0200 == 0
}
