package dto

import (
	"fmt"
	"net/url"
	"strings"
	"time"

	"github.com/tiredbooy/Rum/backend/internal/pkg/config"
)

// Data Transfer Object (DTO)

type CreateDownloadRequest struct {
	URLs        []string `json:"urls" binding:"required,min=1"`
	DestPath    string   `json:"dest_path"`
	Filename    *string  `json:"filename"`
	SpeedLimit  int      `json:"speed_limit"`
	UserAgent   string   `json:"user_agent"`
	Referer     string   `json:"referer"`
	GroupFolder string   `json:"group_folder"`
	MaxRetries  int      `json:"max_retries"`
	AutoStart   bool     `json:"auto_start"`

	// Optional, additive fields (existing clients omit them safely).
	Checksum     string `json:"checksum,omitempty"`
	ChecksumAlgo string `json:"checksum_algo,omitempty"` // "sha256" | "md5"
	StartAt      string `json:"start_at,omitempty"`      // RFC3339
	Category     string `json:"category,omitempty"`
	// NightQueue assigns the download to the night plan ("Download at night").
	NightQueue bool `json:"night_queue,omitempty"`
	// Mirrors are extra links to the same file, used if the main link fails.
	// Only valid with a single URL; at most download.MaxMirrors.
	Mirrors []string `json:"mirrors,omitempty"`
	// AuthUser and AuthPass are sent as Basic. They are not written into the URL.
	AuthUser string `json:"auth_user,omitempty"`
	AuthPass string `json:"auth_pass,omitempty"`
}

// Validate performs field-level validation at the edge, before anything reaches
// the engine. It returns a map of field -> problem so the handler can return all
// problems at once (go-api-design: return field-level errors when practical).
func (r *CreateDownloadRequest) Validate() map[string]string {
	fields := map[string]string{}

	if len(r.URLs) == 0 {
		fields["urls"] = "at least one URL is required"
	}
	for i, raw := range r.URLs {
		raw = strings.TrimSpace(raw)
		if raw == "" {
			fields[fmt.Sprintf("urls[%d]", i)] = "URL must not be empty"
			continue
		}
		u, err := url.Parse(raw)
		if err != nil || u.Scheme == "" || u.Host == "" {
			fields[fmt.Sprintf("urls[%d]", i)] = "must be an absolute http(s) URL"
			continue
		}
		if u.Scheme != "http" && u.Scheme != "https" {
			fields[fmt.Sprintf("urls[%d]", i)] = "scheme must be http or https"
		}
	}

	if len(r.Mirrors) > 0 && len(r.URLs) != 1 {
		fields["mirrors"] = "need exactly one URL"
	}
	if r.SpeedLimit < 0 {
		fields["speed_limit"] = "must be >= 0"
	}
	if r.MaxRetries < 0 {
		fields["max_retries"] = "must be >= 0"
	}
	if msg := validDestPath(r.DestPath); msg != "" {
		fields["dest_path"] = msg
	}

	// Optional checksum: if a checksum is provided, the algo must be supported.
	if strings.TrimSpace(r.Checksum) != "" {
		switch strings.ToLower(strings.TrimSpace(r.ChecksumAlgo)) {
		case "sha256", "md5":
		case "":
			fields["checksum_algo"] = `is required when checksum is set ("sha256" or "md5")`
		default:
			fields["checksum_algo"] = `must be "sha256" or "md5"`
		}
	}

	// Optional start_at: must be RFC3339 when present.
	if strings.TrimSpace(r.StartAt) != "" {
		if _, err := time.Parse(time.RFC3339, strings.TrimSpace(r.StartAt)); err != nil {
			fields["start_at"] = "must be an RFC3339 timestamp"
		}
	}

	if len(fields) == 0 {
		return nil
	}
	return fields
}

// validDestPath returns a problem description for an unsafe per-download
// destination directory, or "" when it is acceptable. The engine re-validates and
// resolves it (download.ResolveDestPath); this gives the client a field error.
func validDestPath(p string) string {
	if strings.ContainsRune(p, 0) {
		return "contains an invalid character"
	}
	for _, seg := range strings.FieldsFunc(p, func(r rune) bool { return r == '/' || r == '\\' }) {
		if seg == ".." {
			return `must not contain ".."`
		}
	}
	return ""
}

// ParsedStartAt returns the parsed StartAt (zero time when empty/invalid). Call
// Validate first to surface a bad value to the client.
func (r *CreateDownloadRequest) ParsedStartAt() time.Time {
	s := strings.TrimSpace(r.StartAt)
	if s == "" {
		return time.Time{}
	}
	t, err := time.Parse(time.RFC3339, s)
	if err != nil {
		return time.Time{}
	}
	return t
}

type DownloadResponse struct {
	ID          string  `json:"id"`
	URL         string  `json:"url"`
	Filename    string  `json:"filename"`
	Status      string  `json:"status"`
	Progress    int     `json:"progress"`
	Downloaded  int64   `json:"downloaded"`
	TotalSize   int64   `json:"total_size"`
	Speed       float64 `json:"speed"`
	Remaining   int64   `json:"remaining"`
	Error       string  `json:"error,omitempty"`
	ErrorCode   string  `json:"error_code,omitempty"`
	Retryable   bool    `json:"retryable,omitempty"`
	NeededBytes int64   `json:"needed_bytes,omitempty"`
	FreeBytes   int64   `json:"free_bytes,omitempty"`
	DiskPath    string  `json:"disk_path,omitempty"`
	// OutputPath is the file's on-disk path; set only by GET /downloads/:id (the
	// desktop shell uses it for the open-folder actions).
	OutputPath  string `json:"output_path,omitempty"`
	FinalHost   string `json:"final_host,omitempty"`
	Category    string `json:"category,omitempty"`
	CreatedAt   string `json:"created_at"`
	CompletedAt string `json:"completed_at,omitempty"`
	// NightQueue marks a download assigned to the night plan; NightPaused that
	// the plan itself paused it (it restarts when the window opens).
	NightQueue  bool `json:"night_queue,omitempty"`
	NightPaused bool `json:"night_paused,omitempty"`
	// ChecksumStatus is "verified" or "mismatch" once the file was compared with
	// a checksum; absent when none was available. ChecksumResultAlgo and
	// ChecksumSource say which hash ("sha256"|"md5") and where it came from
	// ("user"|"header"|"sidecar").
	ChecksumStatus     string `json:"checksum_status,omitempty"`
	ChecksumResultAlgo string `json:"checksum_result_algo,omitempty"`
	ChecksumSource     string `json:"checksum_source,omitempty"`
	// Mirrors are the job's extra links; ActiveMirror the host serving it now
	// ("" = main link).
	Mirrors      []string `json:"mirrors,omitempty"`
	ActiveMirror string   `json:"active_mirror,omitempty"`
}

type BatchCreateResponse struct {
	Jobs []JobInfo `json:"jobs"`
}

type JobInfo struct {
	ID     string `json:"id"`
	URL    string `json:"url"`
	Status string `json:"status"`
	// ErrorCode is set when the job was created already blocked ("disk_full").
	ErrorCode   string `json:"error_code,omitempty"`
	NeededBytes int64  `json:"needed_bytes,omitempty"`
	FreeBytes   int64  `json:"free_bytes,omitempty"`
}

// Priority levels accepted by PATCH /downloads/:id/priority. These string
// values are part of the API contract and are passed straight through to the
// engine's SetJobPriority.
const (
	PriorityLow    = "low"
	PriorityNormal = "normal"
	PriorityHigh   = "high"
)

// SetPriorityRequest changes the scheduling priority of a single download.
type SetPriorityRequest struct {
	Priority string `json:"priority"`
}

// Validate ensures the priority is one of the accepted levels.
func (r *SetPriorityRequest) Validate() map[string]string {
	switch r.Priority {
	case PriorityLow, PriorityNormal, PriorityHigh:
		return nil
	case "":
		return map[string]string{"priority": "is required"}
	default:
		return map[string]string{"priority": `must be one of "low", "normal", "high"`}
	}
}

// SpeedLimitRequest updates the global download speed limit (KB/s, 0 = unlimited).
type SpeedLimitRequest struct {
	SpeedLimitKB *int `json:"speed_limit_kb"`
}

func (r *SpeedLimitRequest) Validate() map[string]string {
	if r.SpeedLimitKB == nil {
		return map[string]string{"speed_limit_kb": "is required"}
	}
	if *r.SpeedLimitKB < 0 {
		return map[string]string{"speed_limit_kb": "must be >= 0 (0 means unlimited)"}
	}
	return nil
}

// ScheduleSettings is the body/response for GET|PUT /settings/schedule. It reuses
// config.SpeedRule (start_hour/end_hour/limit_kbps/days) so there is one rule
// shape across the codebase.
type ScheduleSettings struct {
	ScheduledStartEnabled bool               `json:"scheduled_start_enabled"`
	Rules                 []config.SpeedRule `json:"rules"`
}

// Validate performs light edge validation; config.Setting.Validate does the
// authoritative clamping (hours, days, limits) on Save.
func (s *ScheduleSettings) Validate() map[string]string {
	fields := map[string]string{}
	for i, r := range s.Rules {
		if r.StartHour < 0 || r.StartHour > 23 {
			fields[fmt.Sprintf("rules[%d].start_hour", i)] = "must be 0..23"
		}
		if r.EndHour < 0 || r.EndHour > 23 {
			fields[fmt.Sprintf("rules[%d].end_hour", i)] = "must be 0..23"
		}
		if r.LimitKBps < 0 {
			fields[fmt.Sprintf("rules[%d].limit_kbps", i)] = "must be >= 0 (0 means unlimited)"
		}
		for j, d := range r.Days {
			if d < 0 || d > 6 {
				fields[fmt.Sprintf("rules[%d].days[%d]", i, j)] = "must be 0..6 (0=Sun..6=Sat)"
			}
		}
	}
	if len(fields) == 0 {
		return nil
	}
	return fields
}

// CategorySettings is the body/response for GET|PUT /settings/categories. It
// reuses config.CategoryRule so there is one rule shape across the codebase.
type CategorySettings struct {
	Enabled bool                  `json:"enabled"`
	Rules   []config.CategoryRule `json:"rules"`
}

// Validate ensures each rule has a name and at least one extension before it is
// persisted (config.Setting.Validate also prunes invalid rules defensively).
func (s *CategorySettings) Validate() map[string]string {
	fields := map[string]string{}
	for i, r := range s.Rules {
		if strings.TrimSpace(r.Name) == "" {
			fields[fmt.Sprintf("rules[%d].name", i)] = "is required"
		}
		if len(r.Extensions) == 0 {
			fields[fmt.Sprintf("rules[%d].extensions", i)] = "at least one extension is required"
		}
	}
	if len(fields) == 0 {
		return nil
	}
	return fields
}

// UpdateMirrorsRequest is the body for PUT /downloads/:id/mirrors: the full new
// mirror list (empty clears it).
type UpdateMirrorsRequest struct {
	Mirrors []string `json:"mirrors"`
}

// UpdateURLRequest is the body for PATCH /downloads/:id/url: a fresh link for a
// download whose old one expired. Restart confirms that a link pointing at a
// different file may discard the partial data and download from zero.
type UpdateURLRequest struct {
	URL     string `json:"url"`
	Restart bool   `json:"restart,omitempty"`
}

// Validate requires an absolute http(s) URL.
func (r *UpdateURLRequest) Validate() map[string]string {
	raw := strings.TrimSpace(r.URL)
	if raw == "" {
		return map[string]string{"url": "is required"}
	}
	u, err := url.Parse(raw)
	if err != nil || u.Scheme == "" || u.Host == "" {
		return map[string]string{"url": "must be an absolute http(s) URL"}
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return map[string]string{"url": "scheme must be http or https"}
	}
	return nil
}

// BatchCreateRequest is the body for POST /downloads/batch: a list of URLs plus
// optional shared options applied to every created job.
type BatchCreateRequest struct {
	URLs    []string            `json:"urls" binding:"required,min=1"`
	Options *BatchCreateOptions `json:"options,omitempty"`
}

// BatchCreateOptions are the per-batch options (mirrors the optional fields of
// CreateDownloadRequest). All fields are optional.
type BatchCreateOptions struct {
	Referer      string `json:"referer,omitempty"`
	UserAgent    string `json:"user_agent,omitempty"`
	DestPath     string `json:"dest_path"`
	SpeedLimit   int    `json:"speed_limit"`
	MaxRetries   int    `json:"max_retries"`
	GroupFolder  string `json:"group_folder"`
	Category     string `json:"category"`
	Checksum     string `json:"checksum"`
	ChecksumAlgo string `json:"checksum_algo"`
	StartAt      string `json:"start_at"` // RFC3339
	AutoStart    bool   `json:"auto_start"`
	NightQueue   bool   `json:"night_queue,omitempty"`
}

// BatchCreateResult is one per-URL outcome in the batch response.
type BatchURLError struct {
	URL   string `json:"url"`
	Error string `json:"error"`
}

// BatchCreateResultResponse is the response for POST /downloads/batch.
type BatchCreateResultResponse struct {
	Created []DownloadResponse `json:"created"`
	Errors  []BatchURLError    `json:"errors"`
}
