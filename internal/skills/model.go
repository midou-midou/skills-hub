package skills

import (
	"errors"
	"time"

	"skills-hub/internal/vcs"
)

const (
	FormatVersion   = 1
	MetadataDirName = ".skills-hub"
	StateFileName   = "versions.json"
)

// Scope tells whether an agent directory belongs to the current user or to one
// registered project.
type Scope string

const (
	UserScope    Scope = "user"
	ProjectScope Scope = "project"
)

// Discovery records how an agent directory entered the configuration.
type Discovery string

const (
	DiscoveryBuiltin  Discovery = "builtin"
	DiscoveryOverride Discovery = "override"
	DiscoveryAuto     Discovery = "auto"
	DiscoveryCustom   Discovery = "custom"
)

// Project is a registered project root whose agent directories may be scanned.
type Project struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Path string `json:"path"`
}

// AgentDirectory is one scan and install target root.
type AgentDirectory struct {
	ID           string    `json:"id"`
	Agent        string    `json:"agent"`
	Scope        Scope     `json:"scope"`
	ProjectID    string    `json:"projectId,omitempty"`
	Path         string    `json:"path"`
	Discovery    Discovery `json:"discovery"`
	ReadOnly     bool      `json:"readOnly,omitempty"`
	SyncDisabled bool      `json:"syncDisabled,omitempty"`
}

// Config is the persisted application configuration.
type Config struct {
	FormatVersion int              `json:"formatVersion"`
	RepoSource    string           `json:"repoSource"`
	Directories   []AgentDirectory `json:"directories"`
	Projects      []Project        `json:"projects"`
	ThemePreset   string           `json:"themePreset,omitempty"`
	ThemeDark     bool             `json:"themeDark,omitempty"`
}

// Skill is a managed skill inside the skills repository source.
type Skill struct {
	ID           string    `json:"id"`
	Name         string    `json:"name"`
	Description  string    `json:"description"`
	Source       string    `json:"source"`
	RelativePath string    `json:"relativePath"`
	CreatedAt    time.Time `json:"createdAt"`
}

// FileDigest is the MD5 of one regular file, by slash-separated relative path.
type FileDigest struct {
	Path string `json:"path"`
	MD5  string `json:"md5"`
}

// Version is the content version of one skill.
type Version struct {
	SkillID  string       `json:"skillId"`
	Revision uint64       `json:"revision"`
	MD5      string       `json:"md5"`
	Files    []FileDigest `json:"files"`
	SyncedAt *time.Time   `json:"syncedAt,omitempty"`
}

// Installation states.
const (
	InstallMissing    = "missing"
	InstallHealthy    = "healthy"
	InstallBroken     = "broken"
	InstallConflict   = "conflict"
	InstallPermission = "permission"
	InstallRetry      = "retry"
)

// Skill content states.
const (
	SyncUnknown       = "unknown"
	SyncUnsynced      = "unsynced"
	SyncSynced        = "synced"
	SyncPending       = "pending"
	SyncNeedsRecovery = "needs-recovery"
)

// Installation records one managed link to one target.
type Installation struct {
	SkillID          string    `json:"skillId"`
	TargetID         string    `json:"targetId"`
	Agent            string    `json:"agent"`
	Scope            Scope     `json:"scope"`
	LinkPath         string    `json:"linkPath"`
	ExpectedTarget   string    `json:"expectedTarget"`
	VerifiedRevision *uint64   `json:"verifiedRevision,omitempty"`
	State            string    `json:"state"`
	LastResult       string    `json:"lastResult"`
	UpdatedAt        time.Time `json:"updatedAt"`
}

// Operation stages.
const (
	StagePrepared      = "prepared"
	StageBackedUp      = "backed-up"
	StageLinked        = "linked"
	StageRecordPending = "record-pending"
)

// Operation is an intent persisted before a link or removal changes the disk.
type Operation struct {
	ID           string    `json:"id"`
	Action       string    `json:"action"`
	SkillID      string    `json:"skillId,omitempty"`
	TargetID     string    `json:"targetId,omitempty"`
	Path         string    `json:"path"`
	SourcePath   string    `json:"sourcePath,omitempty"`
	BackupPath   string    `json:"backupPath,omitempty"`
	OriginalType string    `json:"originalType,omitempty"`
	Stage        string    `json:"stage"`
	Error        string    `json:"error,omitempty"`
	CreatedAt    time.Time `json:"createdAt"`
}

const DefaultRemoteCheckIntervalMinutes = 15

// SourceProfile stores preferences and remote state for one configured source.
type SourceProfile struct {
	SelectionSaved             bool             `json:"selectionSaved,omitempty"`
	LastBackgroundSync         time.Time        `json:"lastBackgroundSync,omitempty"`
	LastBackgroundResults      []Result         `json:"lastBackgroundResults,omitempty"`
	LastSourceResults          []Result         `json:"lastSourceResults,omitempty"`
	RepoType                   vcs.Kind         `json:"repoType,omitempty"`
	RepoRoot                   string           `json:"repoRoot,omitempty"`
	LocalSyncIntervalMinutes   int              `json:"localSyncIntervalMinutes,omitempty"`
	RemoteCheckIntervalMinutes int              `json:"remoteCheckIntervalMinutes,omitempty"`
	SelectedSkillIDs           []string         `json:"selectedSkillIds,omitempty"`
	EligibleTargetIDs          []string         `json:"eligibleTargetIds,omitempty"`
	LastSkillManifest          []string         `json:"lastSkillManifest,omitempty"`
	RemoteStatus               RemoteRepoStatus `json:"remoteStatus,omitempty"`
}

type RemoteCheckState string

const (
	RemoteNotApplicable    RemoteCheckState = "not_applicable"
	RemoteUpToDate         RemoteCheckState = "up_to_date"
	RemoteUpdatesAvailable RemoteCheckState = "updates_available"
	RemoteChecking         RemoteCheckState = "checking"
	RemoteUpdating         RemoteCheckState = "updating"
	RemoteError            RemoteCheckState = "error"
)

type RemoteRepoStatus struct {
	State     RemoteCheckState `json:"state,omitempty"`
	CheckedAt time.Time        `json:"checkedAt,omitempty"`
	UpdatedAt time.Time        `json:"updatedAt,omitempty"`
	ErrorCode vcs.Code         `json:"errorCode,omitempty"`
	Message   string           `json:"message,omitempty"`
}

// State is the persisted version file.
type State struct {
	Profile       SourceProfile  `json:"profile"`
	FormatVersion int            `json:"formatVersion"`
	RepoSource    string         `json:"repoSource,omitempty"`
	Skills        []Skill        `json:"skills"`
	Versions      []Version      `json:"versions"`
	Installations []Installation `json:"installations"`
	Operations    []Operation    `json:"operations"`
}

// Status is the unified outcome of one operation on one item.
type Status string

const (
	StatusOK                   Status = "success"
	StatusUnchanged            Status = "unchanged"
	StatusPermissionDenied     Status = "permission-denied"
	StatusAuthorizationPending Status = "auth_pending"
	StatusAuthorizationCancel  Status = "authorization-cancelled"
	StatusConflict             Status = "conflict"
	StatusBrokenLink           Status = "broken-link"
	StatusSourceUnavailable    Status = "source-unavailable"
	StatusRecordFailure        Status = "record-failure"
	StatusNeedsRecovery        Status = "needs-recovery"
	StatusRetry                Status = "retry"
	StatusFailed               Status = "failed"
)

// Success reports whether the status counts as a completed operation.
func (s Status) Success() bool {
	return s == StatusOK || s == StatusUnchanged
}

// Result carries the outcome, cause and recovery for one item.
type Result struct {
	Action     string `json:"action"`
	SkillID    string `json:"skillId,omitempty"`
	SkillName  string `json:"skillName,omitempty"`
	TargetID   string `json:"targetId,omitempty"`
	TargetPath string `json:"targetPath,omitempty"`
	Path       string `json:"path,omitempty"`
	Status     Status `json:"status"`
	Message    string `json:"message,omitempty"`
	Recovery   string `json:"recovery,omitempty"`
	BackupPath string `json:"backupPath,omitempty"`
}

// Errors surfaced to the desktop layer.
var (
	ErrConflict          = errors.New("conflict")
	ErrNotFound          = errors.New("not found")
	ErrNotManaged        = errors.New("target is not a managed link")
	ErrSourceUnavailable = errors.New("source unavailable")
	ErrNoRepoSource      = errors.New("no skills repository source configured")
	ErrVersionConflict   = errors.New("skill changed since it was opened")
	ErrRecoveryRequired  = errors.New("version file needs rebuilding")
)
