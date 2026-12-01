package download

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"sync"
	"time"
)

const (
	StatusPending   = "pending"
	StatusRunning   = "running"
	StatusPaused    = "paused"
	StatusCompleted = "completed"
	StatusError     = "error"
)

type Job struct {
	Mu            sync.RWMutex
	ID            string        `json:"id"`
	URL           string        `json:"url"`
	FileName      string        `json:"file_name"`
	OutputPath    string        `json:"output_path"`
	Status        string        `json:"status"`
	Priority      string        `json:"priority"`
	Downloaded    int64         `json:"downloaded"`
	TotalSize     int64         `json:"total_size"`
	ContentType   string        `json:"content_type"`
	SupportRange  bool          `json:"support_range"`
	Speed         float64       `json:"speed"`
	RemainingTime time.Duration `json:"remaining_time"`
	Error         error         `json:"error"`
	// ErrorCode/Retryable classify Error (see error_codes.go); set by SetError.
	ErrorCode   string             `json:"error_code,omitempty"`
	Retryable   bool               `json:"retryable,omitempty"`
	BatchID     string             `json:"batch_id"`
	CancelFunc  context.CancelFunc `json:"-"`
	CreatedAt   time.Time          `json:"created_at"`
	CompletedAt time.Time          `json:"completed_at"`
	// StartAt, when non-zero, defers automatic start of this job until the time
	// passes (honored by the schedule controller when scheduled-start is on). A
	// zero value means start immediately via the normal flow.
	StartAt time.Time `json:"start_at,omitempty"`

	// Per-job download options threaded from the create/batch request. These
	// overlay the manager's global Options when the job runs. Empty values mean
	// "use the global / default behavior".
	Checksum     string `json:"checksum,omitempty"`
	ChecksumAlgo string `json:"checksum_algo,omitempty"`
	Category     string `json:"category,omitempty"` // forces a category; "" = auto-detect

	// More per-download overrides. Zero values mean "use the global setting".
	// Referer and UserAgent are request headers and may be sensitive: they are
	// persisted for resume but never returned by the API or written to logs.
	// DestPath is the resolved download directory (see ResolveDestPath).
	Referer   string `json:"referer,omitempty"`
	UserAgent string `json:"user_agent,omitempty"`
	// Cookie is a ready-made Cookie header value (from the browser extension).
	// Like Referer it is persisted so a resume still authenticates, but it is
	// never returned by the API nor logged, and it is dropped on cross-host
	// redirects by RedirectPolicy.
	Cookie     string `json:"cookie,omitempty"`
	SpeedLimit int    `json:"speed_limit,omitempty"` // KB/s for this job only
	// Auth is sent as Basic and is not written to jobs.json.
	AuthUser   string `json:"-"`
	AuthPass   string `json:"-"`
	MaxRetries int    `json:"max_retries,omitempty"`
	DestPath   string `json:"dest_path,omitempty"`

	// IntegrityHash is the hex digest of the fully assembled file, recorded on
	// completion when integrity verification was enabled. It lets a later verify
	// re-check the on-disk bytes without contacting the server, and replaces the
	// old practice of leaving a visible *.rumparts sidecar next to every finished
	// download (clutter). IntegrityHashAlgo names the algorithm ("sha256").
	IntegrityHash     string `json:"integrity_hash,omitempty"`
	IntegrityHashAlgo string `json:"integrity_hash_algo,omitempty"`

	// ChecksumStatus is the outcome of comparing the file with a published or
	// user-supplied checksum: "verified", "mismatch", or "" (none available).
	// ChecksumResultAlgo/ChecksumSource say which hash and where it came from.
	ChecksumStatus     string `json:"checksum_status,omitempty"`
	ChecksumResultAlgo string `json:"checksum_result_algo,omitempty"`
	ChecksumSource     string `json:"checksum_source,omitempty"`

	// Interrupted marks a job that was running or queued when the previous
	// session ended (exit, crash, power loss). It is loaded as paused, and
	// ResumeInterruptedJobs restarts exactly these, never a job the user paused
	// by hand. Cleared as soon as the job is started again. Absent in older
	// jobs.json files, which load as false.
	Interrupted bool `json:"interrupted,omitempty"`

	// NightQueue assigns the job to the night plan: it runs only inside the
	// configured night window (see night_plan.go). NightPaused marks a night job
	// the plan itself paused (window closed, cap spent, launched outside the
	// window), so the next window restarts it; a job the user paused by hand
	// never carries it.
	NightQueue  bool `json:"night_queue,omitempty"`
	NightPaused bool `json:"night_paused,omitempty"`

	// FinalHost is the host that answered the first successful probe, after
	// redirects. Shown when a block page is detected.
	FinalHost string `json:"final_host,omitempty"`
	// AllowBlockedPage is a one-time, in-memory override: the next run writes an
	// HTML response even though the job does not expect one. Never persisted.
	AllowBlockedPage bool `json:"-"`

	// Mirrors are extra URLs serving the same file (max MaxMirrors). The engine
	// switches to a verified one when the primary URL fails (see mirror.go).
	// ActiveMirror is the host:port of the mirror the last run was served from;
	// "" means the primary URL.
	Mirrors      []string `json:"mirrors,omitempty"`
	ActiveMirror string   `json:"active_mirror,omitempty"`

	// PendingDeleteAt is set while a delete can still be undone: the job is
	// hidden and its transfer paused, and data removal waits for this deadline.
	// PendingDeleteFile says whether the deadline also deletes the file/partial
	// ("Delete file") or only drops the list entry ("Remove from list").
	// PendingDeleteResume re-queues the job if the delete is undone.
	PendingDeleteAt     time.Time `json:"pending_delete_at,omitzero"`
	PendingDeleteFile   bool      `json:"pending_delete_file,omitempty"`
	PendingDeleteResume bool      `json:"pending_delete_resume,omitempty"`

	// Kind is "" for an ordinary file download and JobKindVideo for a page
	// downloaded through yt-dlp. VideoFormat is the picker key (best, h720,
	// audio, ...); the yt-dlp selector is rebuilt from it on every run.
	Kind        string `json:"kind,omitempty"`
	VideoFormat string `json:"video_format,omitempty"`
}

func (j *Job) GetOutputPath() string   { j.Mu.RLock(); defer j.Mu.RUnlock(); return j.OutputPath }
func (j *Job) SetOutputPath(p string)  { j.Mu.Lock(); defer j.Mu.Unlock(); j.OutputPath = p }
func (j *Job) GetFileName() string     { j.Mu.RLock(); defer j.Mu.RUnlock(); return j.FileName }
func (j *Job) SetFileName(name string) { j.Mu.Lock(); defer j.Mu.Unlock(); j.FileName = name }
func (j *Job) GetStatus() string       { j.Mu.RLock(); defer j.Mu.RUnlock(); return j.Status }
func (j *Job) SetStatus(s string)      { j.Mu.Lock(); defer j.Mu.Unlock(); j.Status = s }
func (j *Job) GetPriority() string     { j.Mu.RLock(); defer j.Mu.RUnlock(); return j.Priority }
func (j *Job) SetPriority(p string)    { j.Mu.Lock(); defer j.Mu.Unlock(); j.Priority = p }
func (j *Job) GetURL() string          { j.Mu.RLock(); defer j.Mu.RUnlock(); return j.URL }
func (j *Job) SetURL(u string)         { j.Mu.Lock(); defer j.Mu.Unlock(); j.URL = u }
func (j *Job) GetDownloaded() int64    { j.Mu.RLock(); defer j.Mu.RUnlock(); return j.Downloaded }
func (j *Job) SetDownloaded(v int64)   { j.Mu.Lock(); defer j.Mu.Unlock(); j.Downloaded = v }
func (j *Job) GetTotalSize() int64     { j.Mu.RLock(); defer j.Mu.RUnlock(); return j.TotalSize }
func (j *Job) SetTotalSize(v int64)    { j.Mu.Lock(); defer j.Mu.Unlock(); j.TotalSize = v }
func (j *Job) GetSpeed() float64       { j.Mu.RLock(); defer j.Mu.RUnlock(); return j.Speed }
func (j *Job) SetSpeed(v float64)      { j.Mu.Lock(); defer j.Mu.Unlock(); j.Speed = v }
func (j *Job) GetRemainingTime() time.Duration {
	j.Mu.RLock()
	defer j.Mu.RUnlock()
	return j.RemainingTime
}
func (j *Job) SetRemainingTime(d time.Duration) {
	j.Mu.Lock()
	defer j.Mu.Unlock()
	j.RemainingTime = d
}
func (j *Job) GetError() error { j.Mu.RLock(); defer j.Mu.RUnlock(); return j.Error }
func (j *Job) SetError(e error) {
	code, retry := ClassifyJobError(e)
	if code == ErrorCodeStalled {
		e = stalledFinalError{} // retries ran out: say so, not "reconnecting"
	}
	j.Mu.Lock()
	defer j.Mu.Unlock()
	j.Error, j.ErrorCode, j.Retryable = e, code, retry
}

// GetErrorCode returns the machine error code and retryable flag for Error.
func (j *Job) GetErrorCode() (string, bool) {
	j.Mu.RLock()
	defer j.Mu.RUnlock()
	return j.ErrorCode, j.Retryable
}

func (j *Job) GetAllowBlockedPage() bool {
	j.Mu.RLock()
	defer j.Mu.RUnlock()
	return j.AllowBlockedPage
}
func (j *Job) SetAllowBlockedPage(v bool) { j.Mu.Lock(); defer j.Mu.Unlock(); j.AllowBlockedPage = v }

func (j *Job) GetCreatedAt() time.Time  { j.Mu.RLock(); defer j.Mu.RUnlock(); return j.CreatedAt }
func (j *Job) SetCreatedAt(v time.Time) { j.Mu.Lock(); defer j.Mu.Unlock(); j.CreatedAt = v }

func (j *Job) GetCompletedAt() time.Time  { j.Mu.RLock(); defer j.Mu.RUnlock(); return j.CompletedAt }
func (j *Job) SetCompletedAt(v time.Time) { j.Mu.Lock(); defer j.Mu.Unlock(); j.CompletedAt = v }

func (j *Job) GetStartAt() time.Time  { j.Mu.RLock(); defer j.Mu.RUnlock(); return j.StartAt }
func (j *Job) SetStartAt(v time.Time) { j.Mu.Lock(); defer j.Mu.Unlock(); j.StartAt = v }

func (j *Job) GetChecksum() string      { j.Mu.RLock(); defer j.Mu.RUnlock(); return j.Checksum }
func (j *Job) SetChecksum(v string)     { j.Mu.Lock(); defer j.Mu.Unlock(); j.Checksum = v }
func (j *Job) GetChecksumAlgo() string  { j.Mu.RLock(); defer j.Mu.RUnlock(); return j.ChecksumAlgo }
func (j *Job) SetChecksumAlgo(v string) { j.Mu.Lock(); defer j.Mu.Unlock(); j.ChecksumAlgo = v }
func (j *Job) GetCategory() string      { j.Mu.RLock(); defer j.Mu.RUnlock(); return j.Category }
func (j *Job) SetCategory(v string)     { j.Mu.Lock(); defer j.Mu.Unlock(); j.Category = v }

func (j *Job) GetReferer() string   { j.Mu.RLock(); defer j.Mu.RUnlock(); return j.Referer }
func (j *Job) GetUserAgent() string { j.Mu.RLock(); defer j.Mu.RUnlock(); return j.UserAgent }
func (j *Job) GetCookie() string    { j.Mu.RLock(); defer j.Mu.RUnlock(); return j.Cookie }
func (j *Job) GetSpeedLimit() int   { j.Mu.RLock(); defer j.Mu.RUnlock(); return j.SpeedLimit }
func (j *Job) SetSpeedLimit(v int)  { j.Mu.Lock(); defer j.Mu.Unlock(); j.SpeedLimit = v }
func (j *Job) SetAuth(user, pass string) {
	j.Mu.Lock()
	j.AuthUser, j.AuthPass = user, pass
	j.Mu.Unlock()
}
func (j *Job) GetAuth() (string, string) {
	j.Mu.RLock()
	defer j.Mu.RUnlock()
	return j.AuthUser, j.AuthPass
}
func (j *Job) GetMaxRetries() int  { j.Mu.RLock(); defer j.Mu.RUnlock(); return j.MaxRetries }
func (j *Job) GetDestPath() string { j.Mu.RLock(); defer j.Mu.RUnlock(); return j.DestPath }

func (j *Job) GetIntegrityHash() string { j.Mu.RLock(); defer j.Mu.RUnlock(); return j.IntegrityHash }

// SetIntegrityHash records the full-file digest and its algorithm together.
// GetChecksumResult returns the checksum outcome ("" = none available).
func (j *Job) GetChecksumResult() (status, algo, source string) {
	j.Mu.RLock()
	defer j.Mu.RUnlock()
	return j.ChecksumStatus, j.ChecksumResultAlgo, j.ChecksumSource
}

// SetChecksumResult records the checksum outcome; "" clears it.
func (j *Job) SetChecksumResult(status, algo, source string) {
	j.Mu.Lock()
	defer j.Mu.Unlock()
	j.ChecksumStatus, j.ChecksumResultAlgo, j.ChecksumSource = status, algo, source
}

func (j *Job) SetIntegrityHash(hash, algo string) {
	j.Mu.Lock()
	defer j.Mu.Unlock()
	j.IntegrityHash = hash
	j.IntegrityHashAlgo = algo
}

// MarkStalled sets the transient ErrorCodeStalled shown while the engine retries
// a stalled attempt. It shares ErrorCode with SetError but is never persisted.
func (j *Job) MarkStalled() {
	j.Mu.Lock()
	defer j.Mu.Unlock()
	j.ErrorCode = ErrorCodeStalled
}

// ClearStalled resets the transient stalled code, leaving real error codes alone.
// The read-locked pre-check keeps the per-read hot path cheap.
func (j *Job) ClearStalled() {
	if j.GetStallCode() == "" {
		return
	}
	j.Mu.Lock()
	if j.ErrorCode == ErrorCodeStalled {
		j.ErrorCode = ""
	}
	j.Mu.Unlock()
}

// GetStallCode returns ErrorCodeStalled while a stalled attempt is being retried.
func (j *Job) GetStallCode() string {
	j.Mu.RLock()
	defer j.Mu.RUnlock()
	if j.ErrorCode == ErrorCodeStalled {
		return ErrorCodeStalled
	}
	return ""
}

func (j *Job) GetNightQueue() bool   { j.Mu.RLock(); defer j.Mu.RUnlock(); return j.NightQueue }
func (j *Job) SetNightQueue(v bool)  { j.Mu.Lock(); defer j.Mu.Unlock(); j.NightQueue = v }
func (j *Job) GetNightPaused() bool  { j.Mu.RLock(); defer j.Mu.RUnlock(); return j.NightPaused }
func (j *Job) SetNightPaused(v bool) { j.Mu.Lock(); defer j.Mu.Unlock(); j.NightPaused = v }
func (j *Job) GetInterrupted() bool  { j.Mu.RLock(); defer j.Mu.RUnlock(); return j.Interrupted }
func (j *Job) SetInterrupted(v bool) { j.Mu.Lock(); defer j.Mu.Unlock(); j.Interrupted = v }

func (j *Job) GetCancelFunc() context.CancelFunc {
	j.Mu.RLock()
	defer j.Mu.RUnlock()
	return j.CancelFunc
}
func (j *Job) SetCancelFunc(c context.CancelFunc) {
	j.Mu.Lock()
	defer j.Mu.Unlock()
	j.CancelFunc = c
}

// jobJSON mirrors Job's JSON-tagged fields (minus the mutex and the CancelFunc
// that is json:"-") so the Job can be marshaled while holding its read lock
// without copying the embedded sync.RWMutex (which `go vet` rightly forbids).
// The field tags match Job exactly, so the on-disk format is unchanged.
type jobJSON struct {
	ID                 string        `json:"id"`
	URL                string        `json:"url"`
	FileName           string        `json:"file_name"`
	OutputPath         string        `json:"output_path"`
	Status             string        `json:"status"`
	Priority           string        `json:"priority"`
	Downloaded         int64         `json:"downloaded"`
	TotalSize          int64         `json:"total_size"`
	ContentType        string        `json:"content_type"`
	SupportRange       bool          `json:"support_range"`
	Speed              float64       `json:"speed"`
	RemainingTime      time.Duration `json:"remaining_time"`
	Error              string        `json:"error,omitempty"`
	ErrorCode          string        `json:"error_code,omitempty"`
	Retryable          bool          `json:"retryable,omitempty"`
	BatchID            string        `json:"batch_id"`
	CreatedAt          time.Time     `json:"created_at"`
	CompletedAt        time.Time     `json:"completed_at"`
	StartAt            time.Time     `json:"start_at,omitempty"`
	Checksum           string        `json:"checksum,omitempty"`
	ChecksumAlgo       string        `json:"checksum_algo,omitempty"`
	Category           string        `json:"category,omitempty"`
	Referer            string        `json:"referer,omitempty"`
	UserAgent          string        `json:"user_agent,omitempty"`
	Cookie             string        `json:"cookie,omitempty"`
	SpeedLimit         int           `json:"speed_limit,omitempty"`
	MaxRetries         int           `json:"max_retries,omitempty"`
	DestPath           string        `json:"dest_path,omitempty"`
	IntegrityHash      string        `json:"integrity_hash,omitempty"`
	IntegrityHashAlgo  string        `json:"integrity_hash_algo,omitempty"`
	ChecksumStatus     string        `json:"checksum_status,omitempty"`
	ChecksumResultAlgo string        `json:"checksum_result_algo,omitempty"`
	ChecksumSource     string        `json:"checksum_source,omitempty"`
	Interrupted        bool          `json:"interrupted,omitempty"`
	NightQueue         bool          `json:"night_queue,omitempty"`
	NightPaused        bool          `json:"night_paused,omitempty"`
	// Disk-full details, so a job waiting for space still shows the numbers (and
	// is recognised by the disk watcher) after a restart.
	NeededBytes  int64    `json:"needed_bytes,omitempty"`
	FreeBytes    int64    `json:"free_bytes,omitempty"`
	DiskPath     string   `json:"disk_path,omitempty"`
	FinalHost    string   `json:"final_host,omitempty"`
	Mirrors      []string `json:"mirrors,omitempty"`
	ActiveMirror string   `json:"active_mirror,omitempty"`

	PendingDeleteAt     time.Time `json:"pending_delete_at,omitzero"`
	PendingDeleteFile   bool      `json:"pending_delete_file,omitempty"`
	PendingDeleteResume bool      `json:"pending_delete_resume,omitempty"`

	Kind        string `json:"kind,omitempty"`
	VideoFormat string `json:"video_format,omitempty"`
}

// MarshalJSON serializes a Job under its read lock. Without this, persisting the
// job set (saveToDisk) reads job fields via reflection while a running download
// concurrently mutates them (status, downloaded, output path), which the race
// detector flags. Taking Mu.RLock here pairs with the field setters' Mu.Lock to
// make persistence race-free.
func (j *Job) MarshalJSON() ([]byte, error) {
	j.Mu.RLock()
	defer j.Mu.RUnlock()
	out := jobJSON{
		ID:                 j.ID,
		URL:                j.URL,
		FileName:           j.FileName,
		OutputPath:         j.OutputPath,
		Status:             j.Status,
		Priority:           j.Priority,
		Downloaded:         j.Downloaded,
		TotalSize:          j.TotalSize,
		ContentType:        j.ContentType,
		SupportRange:       j.SupportRange,
		Speed:              j.Speed,
		RemainingTime:      j.RemainingTime,
		Error:              errString(j.Error),
		ErrorCode:          persistedCode(j.ErrorCode, j.Error != nil),
		Retryable:          j.Retryable,
		BatchID:            j.BatchID,
		CreatedAt:          j.CreatedAt,
		CompletedAt:        j.CompletedAt,
		StartAt:            j.StartAt,
		Checksum:           j.Checksum,
		ChecksumAlgo:       j.ChecksumAlgo,
		Category:           j.Category,
		Referer:            j.Referer,
		UserAgent:          j.UserAgent,
		Cookie:             persistedCookie(j),
		SpeedLimit:         j.SpeedLimit,
		MaxRetries:         j.MaxRetries,
		DestPath:           j.DestPath,
		IntegrityHash:      j.IntegrityHash,
		IntegrityHashAlgo:  j.IntegrityHashAlgo,
		ChecksumStatus:     j.ChecksumStatus,
		ChecksumResultAlgo: j.ChecksumResultAlgo,
		ChecksumSource:     j.ChecksumSource,
		Interrupted:        j.Interrupted,
		NightQueue:         j.NightQueue,
		NightPaused:        j.NightPaused,
	}
	if df, ok := AsDiskFull(j.Error); ok {
		out.ErrorCode = ErrorCodeDiskFull
		out.NeededBytes, out.FreeBytes, out.DiskPath = df.NeededBytes, df.FreeBytes, df.Path
	}
	out.FinalHost = j.FinalHost
	out.Mirrors, out.ActiveMirror = append([]string(nil), j.Mirrors...), j.ActiveMirror
	out.PendingDeleteAt, out.PendingDeleteFile, out.PendingDeleteResume =
		j.PendingDeleteAt, j.PendingDeleteFile, j.PendingDeleteResume
	out.Kind, out.VideoFormat = j.Kind, j.VideoFormat
	return json.Marshal(out)
}

// persistedCode drops the transient stalled code (set while a retry is in
// flight, with no Error): it would be stale after a crash. A job that FAILED
// stalled has an Error and keeps its code.
func persistedCode(c string, hasError bool) string {
	if c == ErrorCodeStalled && !hasError {
		return ""
	}
	return c
}

// errString renders an error as its message, or "" when nil. Used so the Error
// field persists as a plain JSON string that round-trips, instead of the old
// `"error":{}` object that an `error` interface marshals to and then fails to
// unmarshal (which silently wiped the whole jobs.json on load).
func errString(e error) string {
	if e == nil {
		return ""
	}
	return e.Error()
}

// UnmarshalJSON restores a Job from disk, decoding the Error field tolerantly via
// json.RawMessage so BOTH the current string form (`"error":"msg"`) and the legacy
// object form (`"error":{}`) written by older builds load without error. The old
// code path rejected the ENTIRE jobs.json on a single un-decodable error field,
// silently erasing the user's download history. A fresh Job is not yet shared, so
// no locking is needed here.
func (j *Job) UnmarshalJSON(data []byte) error {
	var in struct {
		ID                 string          `json:"id"`
		URL                string          `json:"url"`
		FileName           string          `json:"file_name"`
		OutputPath         string          `json:"output_path"`
		Status             string          `json:"status"`
		Priority           string          `json:"priority"`
		Downloaded         int64           `json:"downloaded"`
		TotalSize          int64           `json:"total_size"`
		ContentType        string          `json:"content_type"`
		SupportRange       bool            `json:"support_range"`
		Speed              float64         `json:"speed"`
		RemainingTime      time.Duration   `json:"remaining_time"`
		Error              json.RawMessage `json:"error"`
		ErrorCode          string          `json:"error_code"`
		Retryable          bool            `json:"retryable"`
		BatchID            string          `json:"batch_id"`
		CreatedAt          time.Time       `json:"created_at"`
		CompletedAt        time.Time       `json:"completed_at"`
		StartAt            time.Time       `json:"start_at"`
		Checksum           string          `json:"checksum"`
		ChecksumAlgo       string          `json:"checksum_algo"`
		Category           string          `json:"category"`
		Referer            string          `json:"referer"`
		UserAgent          string          `json:"user_agent"`
		Cookie             string          `json:"cookie"`
		SpeedLimit         int             `json:"speed_limit"`
		MaxRetries         int             `json:"max_retries"`
		DestPath           string          `json:"dest_path"`
		IntegrityHash      string          `json:"integrity_hash"`
		IntegrityHashAlgo  string          `json:"integrity_hash_algo"`
		ChecksumStatus     string          `json:"checksum_status"`
		ChecksumResultAlgo string          `json:"checksum_result_algo"`
		ChecksumSource     string          `json:"checksum_source"`
		Interrupted        bool            `json:"interrupted"`
		NightQueue         bool            `json:"night_queue"`
		NightPaused        bool            `json:"night_paused"`
		NeededBytes        int64           `json:"needed_bytes"`
		FreeBytes          int64           `json:"free_bytes"`
		DiskPath           string          `json:"disk_path"`
		FinalHost          string          `json:"final_host"`
		Mirrors            []string        `json:"mirrors"`
		ActiveMirror       string          `json:"active_mirror"`

		PendingDeleteAt     time.Time `json:"pending_delete_at"`
		PendingDeleteFile   bool      `json:"pending_delete_file"`
		PendingDeleteResume bool      `json:"pending_delete_resume"`

		Kind        string `json:"kind"`
		VideoFormat string `json:"video_format"`
	}
	if err := json.Unmarshal(data, &in); err != nil {
		return err
	}
	j.ID = in.ID
	j.URL = in.URL
	j.FileName = in.FileName
	j.OutputPath = in.OutputPath
	j.Status = in.Status
	j.Priority = in.Priority
	j.Downloaded = in.Downloaded
	j.TotalSize = in.TotalSize
	j.ContentType = in.ContentType
	j.SupportRange = in.SupportRange
	j.Speed = in.Speed
	j.RemainingTime = in.RemainingTime
	j.Error = parseJobError(in.Error)
	if in.ErrorCode == ErrorCodeDiskFull {
		j.Error = &DiskFullError{NeededBytes: in.NeededBytes, FreeBytes: in.FreeBytes, Path: in.DiskPath}
	}
	j.ErrorCode, j.Retryable = in.ErrorCode, in.Retryable
	if j.Error != nil && j.ErrorCode == "" {
		// Older files carry only the message: classify it so history gets codes too.
		j.ErrorCode, j.Retryable = ClassifyJobError(j.Error)
	}
	j.BatchID = in.BatchID
	j.CreatedAt = in.CreatedAt
	j.CompletedAt = in.CompletedAt
	j.StartAt = in.StartAt
	j.Checksum = in.Checksum
	j.ChecksumAlgo = in.ChecksumAlgo
	j.Category = in.Category
	j.Referer = in.Referer
	j.UserAgent = in.UserAgent
	j.Cookie = in.Cookie
	j.SpeedLimit = in.SpeedLimit
	j.MaxRetries = in.MaxRetries
	j.DestPath = in.DestPath
	j.IntegrityHash = in.IntegrityHash
	j.IntegrityHashAlgo = in.IntegrityHashAlgo
	j.ChecksumStatus, j.ChecksumResultAlgo, j.ChecksumSource = in.ChecksumStatus, in.ChecksumResultAlgo, in.ChecksumSource
	j.Interrupted = in.Interrupted
	j.NightQueue, j.NightPaused = in.NightQueue, in.NightPaused
	j.FinalHost = in.FinalHost
	j.Mirrors, j.ActiveMirror = in.Mirrors, in.ActiveMirror
	j.PendingDeleteAt, j.PendingDeleteFile, j.PendingDeleteResume =
		in.PendingDeleteAt, in.PendingDeleteFile, in.PendingDeleteResume
	j.Kind, j.VideoFormat = in.Kind, in.VideoFormat
	return nil
}

// parseJobError decodes a persisted error field tolerantly: a JSON string becomes
// an error carrying that message; null/empty or a legacy object form (`{}`, which
// older builds wrote for any non-nil error) becomes nil. The job's error STATE is
// preserved separately via Status, so dropping an unrecoverable legacy message
// never loses the fact that the job failed.
func parseJobError(raw json.RawMessage) error {
	s := strings.TrimSpace(string(raw))
	if s == "" || s == "null" {
		return nil
	}
	if s[0] == '"' {
		var msg string
		if err := json.Unmarshal(raw, &msg); err == nil && msg != "" {
			return errors.New(msg)
		}
	}
	return nil
}

// persistedCookie is the cookie to write to jobs.json: only while the job can
// still need it (resume / retry). A finished download keeps no secret on disk.
// Caller holds j.Mu (MarshalJSON does).
func persistedCookie(j *Job) string {
	if j.Status == StatusCompleted {
		return ""
	}
	return j.Cookie
}
