package download

import (
	"context"
	"fmt"
	"log"
	"mime"
	"path/filepath"
	"runtime/debug"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"golang.org/x/sync/errgroup"

	"github.com/google/uuid"
	"github.com/tiredbooy/Rum/backend/internal/pkg/api/dto"
	"github.com/tiredbooy/Rum/backend/internal/pkg/config"
	filesystem "github.com/tiredbooy/Rum/backend/internal/pkg/file-system"
	"github.com/tiredbooy/Rum/backend/internal/pkg/format"
	"github.com/tiredbooy/Rum/backend/internal/pkg/power"
	"github.com/tiredbooy/Rum/backend/internal/pkg/scheduler"
	"github.com/tiredbooy/Rum/backend/internal/pkg/utils"
)

// testCompletionHook, when non-nil, is invoked with a job id right after the job
// finishes (success, error, or pause). It exists only so tests can observe
// completion ordering without depending on disk persistence; production code
// leaves it nil. Access is guarded by testHookMu so a download goroutine reading
// the hook never races a test reassigning it.
var (
	testHookMu         sync.Mutex
	testCompletionHook func(id string)
)

func setTestCompletionHook(f func(id string)) func(id string) {
	testHookMu.Lock()
	defer testHookMu.Unlock()
	prev := testCompletionHook
	testCompletionHook = f
	return prev
}

func fireTestCompletionHook(id string) {
	testHookMu.Lock()
	f := testCompletionHook
	testHookMu.Unlock()
	if f != nil {
		f(id)
	}
}

type JobManager struct {
	mu             sync.RWMutex
	jobs           map[string]*Job
	urls           map[string]string
	opt            *Options
	subMu          sync.RWMutex
	subscribers    map[string][]chan dto.ProgressUpdate
	allSubscribers []chan dto.ProgressUpdate
	sortBy         SortField
	batchCounters  map[string]int32
	batchMu        sync.Mutex
	config         config.Setting

	// sched is the priority-aware concurrency gate. At most opt.Parallel jobs run
	// at once; queued jobs are granted highest-priority-first. A single dispatcher
	// goroutine pulls runnable ids from it and launches downloads.
	sched          *scheduler.Scheduler
	dispatchCtx    context.Context
	dispatchCancel context.CancelFunc
	dispatchWG     sync.WaitGroup
	shutdownOnce   sync.Once

	// runWG tracks live download goroutines so GracefulShutdown can wait for
	// them to flush their resume state after being paused.
	runWG sync.WaitGroup

	// inhibitor keeps the system awake while downloads run (nil = off);
	// fin runs the global "when all downloads finish" action.
	inhibitor atomic.Pointer[power.Inhibitor]
	fin       *finishAction

	// reconnectGaveUp holds ids of failed jobs auto-resume has abandoned; they
	// no longer count as queued for the finish action. Cleared by StartJob.
	reconnectGaveUp sync.Map

	// saveMu guards the debounced-persist state below. It is never held while
	// taking m.mu in the requesting path (see requestSave).
	saveMu     sync.Mutex
	saveTimer  *time.Timer
	saveClosed bool

	// appliedProxy / appliedBlockPrivate remember the transport-shaping settings
	// the current opt.Downloader was built with. ApplySettings rebuilds the
	// Downloader only when one of them actually changes, so a routine settings
	// PATCH does not needlessly throw away the connection pool and cookie jar.
	// transportApplied guards the zero value (an empty proxy is a real state).
	appliedProxy        string
	appliedBlockPrivate bool
	transportApplied    bool

	// undoWindow is how long a soft delete can be undone (0 = default);
	// deleteTimers holds the deadline timer per hidden job. Both under mu.
	undoWindow   time.Duration
	deleteTimers map[string]*time.Timer
	// finalizeMu serialises deadline finalizes with Shutdown; deletesStopped
	// (under finalizeMu) makes timers that fire after Shutdown do nothing.
	finalizeMu     sync.Mutex
	deletesStopped bool
	// nightCapHit is set by the NightController while the night window's data
	// cap is spent; NightHolds then keeps night jobs from (re)starting.
	nightCapHit atomic.Bool
	// nightUsed is bytes counted toward the current window's cap.
	nightUsed atomic.Int64
}

type SortField string

var (
	statusPriority = map[string]int{
		StatusRunning:   1,
		StatusPending:   2,
		StatusPaused:    3,
		StatusCompleted: 4,
		StatusError:     5,
	}
	SortByName      SortField = "name"
	SortByCreatedAt SortField = "created_at"
)

type DashboardStats struct {
	ActiveDownloads   int     `json:"active_downloads"`
	CompletedToday    int     `json:"completed_today"`
	DownloadedTodayGB float64 `json:"downloaded_today_gb"`
	CurrentSpeedMBps  float64 `json:"current_speed_mbps"`
}

func NewJobManager(opt *Options) *JobManager {
	if opt == nil {
		opt = &Options{Parallel: 1, SpeedLimit: 0}
	}
	if opt.Parallel < 1 {
		opt.Parallel = 1
	}
	// Enable segmented (multi-connection) downloads by default when the caller
	// did not specify a connection count. Setting Connections to 1 explicitly
	// keeps the legacy single-stream behavior.
	if opt.Connections == 0 {
		opt.Connections = defaultConnections
	}

	var setting config.Setting
	setting.LoadSettingMetadata()

	dispatchCtx, dispatchCancel := context.WithCancel(context.Background())

	m := &JobManager{
		jobs:           make(map[string]*Job),
		urls:           make(map[string]string),
		opt:            opt,
		subscribers:    make(map[string][]chan dto.ProgressUpdate),
		batchCounters:  make(map[string]int32),
		config:         setting,
		sched:          scheduler.New(opt.Parallel),
		dispatchCtx:    dispatchCtx,
		dispatchCancel: dispatchCancel,
	}

	m.fin = m.newFinishAction()

	m.mu.Lock()
	m.loadFromDisk()
	m.mu.Unlock()

	// Start the single dispatcher goroutine. It is the only goroutine that ever
	// launches a download, so concurrency is bounded by the scheduler. It exits
	// when Shutdown cancels dispatchCtx / closes the scheduler (leak-free).
	m.dispatchWG.Add(1)
	go m.dispatch()

	return m
}

// dispatch is the single goroutine that turns scheduler grants into running
// downloads. It blocks in Next until a slot is free and a job is queued, then
// launches that job. Each launched download's defer calls sched.Done so the slot
// is always released. It returns when the scheduler is closed (Shutdown).
func (m *JobManager) dispatch() {
	defer m.dispatchWG.Done()
	for {
		id, ok := m.sched.Next(m.dispatchCtx)
		if !ok {
			return // scheduler closed or context cancelled
		}

		// Re-check the job is still eligible at the moment a slot opens. It may
		// have been deleted, completed, or paused while queued; if so, release the
		// slot and move on instead of (re)starting it.
		m.mu.Lock()
		job, exists := m.jobs[id]
		if !exists {
			m.mu.Unlock()
			m.sched.Done(id)
			continue
		}
		status := job.GetStatus()
		if status != StatusPending && status != StatusPaused {
			m.mu.Unlock()
			m.sched.Done(id)
			continue
		}
		// The night plan parked this job (window closed) while it waited for a
		// slot: do not start it now.
		if status == StatusPaused && job.GetNightPaused() {
			m.mu.Unlock()
			m.sched.Done(id)
			continue
		}
		// Establish the per-job cancellable context now (before running) so PauseJob
		// can cancel it once the job is running.
		bgCtx, cancel := context.WithCancel(context.Background())
		job.SetStatus(StatusRunning)
		job.SetCancelFunc(cancel)
		m.mu.Unlock()
		m.requestSave()

		// release frees the scheduler slot. It is called as soon as the transfer
		// finishes (before slow post-completion side effects like notifications),
		// and again via defer as a panic-safe net. sync.Once makes it idempotent so
		// the slot is freed exactly once.
		var releaseOnce sync.Once
		release := func() { releaseOnce.Do(func() { m.sched.Done(id) }) }

		m.fin.activity() // new work voids a pending sleep/shutdown countdown
		holdAwake := m.inhibitor.Load().Hold()

		m.runWG.Add(1)
		go func(id string, ctx context.Context, cancel context.CancelFunc, release func()) {
			defer m.runWG.Done()
			defer holdAwake()
			defer release()
			defer m.recoverJob(id) // turn a panic into one failed job, not a dead app
			m.runDownload(ctx, id, cancel, release)
		}(id, bgCtx, cancel, release)
	}
}

func (m *JobManager) loadFromDisk() {
	LoadJobsFromDisk(m.jobs, m.urls)
	m.resolvePendingDeletesLocked()
}

// recoverJob is the deferred panic safety net for download goroutines. An
// unrecovered panic in a goroutine crashes the entire process, taking every
// other in-flight download with it. Instead we recover, log with a stack, mark
// just this job failed, and persist — the app and other downloads survive.
func (m *JobManager) recoverJob(jobID string) {
	r := recover()
	if r == nil {
		return
	}
	log.Printf("PANIC in download goroutine job=%s: %v\n%s", jobID, r, debug.Stack())
	m.mu.Lock()
	if job := m.jobs[jobID]; job != nil {
		job.SetStatus(StatusError)
		job.SetError(fmt.Errorf("internal error: %v", r))
	}
	m.mu.Unlock()
	m.saveToDisk()
}

// saveJobsSnapshotLocked copies the job pointers into a fresh slice. The caller
// MUST hold m.mu (read or write): ranging the live map without the lock while
// another goroutine writes it is a fatal, unrecoverable "concurrent map
// iteration and map write" crash.
func (m *JobManager) saveJobsSnapshotLocked() []*Job {
	snap := make([]*Job, 0, len(m.jobs))
	for _, j := range m.jobs {
		snap = append(snap, j)
	}
	return snap
}

// saveToDisk persists the job set. Safe to call WITHOUT holding m.mu: it takes a
// read lock just long enough to snapshot the map, then writes outside the lock.
func (m *JobManager) saveToDisk() {
	m.mu.RLock()
	snap := m.saveJobsSnapshotLocked()
	m.mu.RUnlock()
	PersistJobs(snap)
}

// saveToDiskLocked persists the job set when the caller ALREADY holds m.mu
// (re-locking would deadlock — sync.RWMutex is not reentrant). The atomic file
// write happens under the held lock.
func (m *JobManager) saveToDiskLocked() {
	PersistJobs(m.saveJobsSnapshotLocked())
}

// saveDebounce coalesces the persists triggered by status transitions so a burst
// of starts costs one write, not one per job.
const saveDebounce = 300 * time.Millisecond

// requestSave schedules a persist shortly after a job enters running/pending, so
// a crash or power loss mid-download leaves jobs.json saying the job was in
// flight (and ResumeInterruptedJobs can pick it up). Never call it while holding
// m.mu: the timer callback takes saveMu then m.mu.
func (m *JobManager) requestSave() {
	m.saveMu.Lock()
	defer m.saveMu.Unlock()
	if m.saveClosed || m.saveTimer != nil {
		return
	}
	m.saveTimer = time.AfterFunc(saveDebounce, func() {
		m.saveMu.Lock()
		defer m.saveMu.Unlock()
		m.saveTimer = nil
		if m.saveClosed {
			return
		}
		m.saveToDisk()
	})
}

// stopSaves cancels a pending debounced persist, waits for one in flight, and
// refuses further requests. It reports whether a persist was still pending so
// Shutdown can flush it.
func (m *JobManager) stopSaves() (pending bool) {
	m.saveMu.Lock()
	defer m.saveMu.Unlock()
	m.saveClosed = true
	if m.saveTimer != nil {
		pending = m.saveTimer.Stop()
		m.saveTimer = nil
	}
	return pending
}

func (m *JobManager) GetJobIDByURL(url string) (string, bool) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	id, ok := m.urls[url]
	return id, ok
}

// JobCreateOptions carries optional per-job fields threaded from the create /
// batch API onto newly created jobs. All fields are optional; zero values mean
// "no override".
type JobCreateOptions struct {
	Checksum     string
	ChecksumAlgo string
	Category     string
	StartAt      time.Time
	NightQueue   bool // assign to the night plan (runs only inside the window)

	// Per-download overrides; zero values mean "use the global setting".
	Referer   string
	UserAgent string
	Cookie    string // Cookie header value; never logged or returned
	FileName  string // suggested file name (the browser's); wins over the probe's
	// RequireProbe refuses a link whose probe got no answer or an error status
	// (instead of queueing a job that is bound to fail). The browser extension
	// sets it: it cancels the browser's own copy once Rum accepts.
	RequireProbe bool
	SpeedLimit   int // KB/s for this job only
	MaxRetries   int
	DestPath     string // directory; relative paths resolve under the download folder
	// Mirrors are extra URLs for the same file (single-URL creates only).
	Mirrors []string
	// AuthUser and AuthPass are sent as Basic and are not stored on disk.
	AuthUser string
	AuthPass string
}

// CreateJobsFromURLsWithOptions creates jobs for the given URLs (same dedupe /
// HEAD / validation behavior as CreateJobsFromURLs) and stamps the optional
// per-job fields (checksum, category, scheduled start) onto each created job,
// persisting them. It returns the newly created jobs.
func (m *JobManager) CreateJobsFromURLsWithOptions(urls []string, opts JobCreateOptions) ([]*Job, error) {
	// Validate the destination before any network work, and carry the resolved
	// directory so the file-conflict check at creation looks in the right place.
	m.mu.RLock()
	base := m.opt.Out
	m.mu.RUnlock()
	for name, v := range map[string]string{"referer": opts.Referer, "user_agent": opts.UserAgent, "cookie": opts.Cookie, "file_name": opts.FileName} {
		if strings.ContainsAny(v, "\r\n\x00") {
			return nil, &CodedError{
				Code: codeValidation,
				Kind: KindValidation,
				Err:  fmt.Errorf("invalid %s: contains a control character", name),
			}
		}
	}
	dest, err := ResolveDestPath(base, opts.DestPath)
	if err != nil {
		return nil, err
	}
	opts.DestPath = dest
	if len(opts.Mirrors) > 0 {
		if len(urls) != 1 {
			return nil, mirrorValidationError("mirrors need exactly one link")
		}
		if opts.Mirrors, err = NormalizeMirrors(urls[0], opts.Mirrors); err != nil {
			return nil, err
		}
	}

	jobs, err := m.createJobs(urls, opts)
	if err != nil {
		return nil, err
	}
	if len(jobs) == 0 {
		return jobs, nil
	}

	for _, job := range jobs {
		if opts.Checksum != "" {
			job.SetChecksum(opts.Checksum)
			job.SetChecksumAlgo(opts.ChecksumAlgo)
		}
		if opts.Category != "" {
			job.SetCategory(opts.Category)
		}
		if !opts.StartAt.IsZero() {
			job.SetStartAt(opts.StartAt)
		}
		if opts.NightQueue {
			job.SetNightQueue(true)
		}
		if len(opts.Mirrors) > 0 {
			job.SetMirrors(opts.Mirrors)
		}
		if opts.AuthUser != "" {
			job.SetAuth(opts.AuthUser, opts.AuthPass)
		}
	}

	m.mu.Lock()
	m.saveToDiskLocked()
	m.mu.Unlock()
	return jobs, nil
}

func (m *JobManager) finishedSame(name string, size int64) bool {
	if name == "" || size <= 0 {
		return false
	}
	m.mu.RLock()
	defer m.mu.RUnlock()
	for _, j := range m.jobs {
		if j.GetStatus() == StatusCompleted && j.GetFileName() == name && j.GetTotalSize() == size {
			return true
		}
	}
	return false
}

func (m *JobManager) CreateJobsFromURLs(urls []string) ([]*Job, error) {
	return m.createJobs(urls, JobCreateOptions{})
}

// createJobs is the shared creation path. Only the per-download header / limit /
// destination overrides in opts are applied here (they must be known before the
// HEAD probe and the conflict check); the remaining fields are stamped by
// CreateJobsFromURLsWithOptions. opts.DestPath must already be resolved.
func (m *JobManager) createJobs(urls []string, opts JobCreateOptions) ([]*Job, error) {
	if len(urls) == 0 {
		return nil, fmt.Errorf("no URLs provided")
	}

	// 1. Filter already known URLs
	m.mu.RLock()
	var toHead []string
	for _, u := range urls {
		// Reject unsupported schemes / malformed URLs at the edge (http/https
		// only). This blocks file://, data:, etc. before any network or disk work.
		if err := ValidateURL(u); err != nil {
			log.Printf("skipping invalid URL %q: %v", u, err)
			continue
		}
		if _, exists := m.urls[u]; !exists {
			toHead = append(toHead, u)
		}
	}
	m.mu.RUnlock()

	if len(toHead) == 0 {
		return nil, nil
	}

	// 2. Prepare downloader with current user agent
	userAgent := m.opt.UserAgent
	if userAgent == "" {
		userAgent = utils.GetRandomUserAgent()
	}
	if opts.UserAgent != "" {
		userAgent = opts.UserAgent
	}
	referer := m.opt.Referer
	if opts.Referer != "" {
		referer = opts.Referer
	}
	downloader := NewDownloader(userAgent, referer)
	if opts.Cookie != "" {
		downloader.Headers["Cookie"] = opts.Cookie
	}

	// 3. Run HEAD requests with bounded concurrency and a per-request timeout.
	//
	// The timeout is enforced via context.WithTimeout on the HTTP request
	// itself (HeadWithFallbackContext), so a slow/hung probe makes the
	// underlying Do() return promptly. The previous implementation raced an
	// inner goroutine against time.After, leaking the goroutine (and its TCP
	// connection) whenever the probe hung past the timeout.
	var maxConcurrent int = 5
	if m.opt.Parallel > 5 {
		maxConcurrent = m.opt.Parallel
	}
	if maxConcurrent < 1 {
		maxConcurrent = 5
	}
	const perRequestTimeout = 60 * time.Second

	type headRes struct {
		url  string
		info *HeaderInfo
		err  error
	}
	results := make([]headRes, len(toHead))

	g, gctx := errgroup.WithContext(context.Background())
	g.SetLimit(maxConcurrent)
	for i, u := range toHead {
		i, u := i, u
		g.Go(func() error {
			reqCtx, cancel := context.WithTimeout(gctx, perRequestTimeout)
			defer cancel()
			info, err := downloader.HeadWithFallbackContext(reqCtx, u)
			results[i] = headRes{url: u, info: info, err: err}
			return nil // probe failures are per-URL, never abort the group
		})
	}
	_ = g.Wait()

	// 4. Build jobs from successful HEAD responses
	var newJobs []*Job
	for _, res := range results {
		if res.err != nil {
			log.Printf("HEAD failed for %s: %v", res.url, res.err)
			continue
		}
		if res.info == nil {
			log.Printf("HEAD returned nil info for %s", res.url)
			continue
		}

		if opts.RequireProbe && (res.info.StatusCode == 0 || res.info.StatusCode >= 400) {
			log.Printf("probe refused for %s (status %d)", RedactURL(res.url), res.info.StatusCode)
			continue
		}

		fileName := m.extractFileName(res.url, res.info)
		if opts.FileName != "" && len(toHead) == 1 {
			fileName = filesystem.SanitizeFileName(opts.FileName)
		}
		totalSize := utils.ConvertSizeToInt(res.info.ContentSize)
		if totalSize == 0 && !res.info.SupportsRange {
			// Might be a streaming URL – handle accordingly
			log.Printf("Warning: %s has zero size and no range support", res.url)
		}

		job := &Job{
			ID:           uuid.New().String(),
			URL:          res.url,
			OutputPath:   "",
			FileName:     fileName,
			TotalSize:    totalSize,
			ContentType:  res.info.ContentType,
			FinalHost:    res.info.FinalHost,
			SupportRange: res.info.SupportsRange,
			Status:       StatusPending,
			CreatedAt:    time.Now(),
			Referer:      opts.Referer,
			UserAgent:    opts.UserAgent,
			Cookie:       opts.Cookie,
			SpeedLimit:   opts.SpeedLimit,
			MaxRetries:   opts.MaxRetries,
			DestPath:     opts.DestPath,
		}

		// Apply the file-conflict policy ONCE, here at creation, where the
		// filename is known and the job has no partial of its own yet. We store
		// the resolved name on the job so PrepareOutputPath stays deterministic
		// (resume in a later session recomputes the same path). Without this a
		// normal (non-categorized) download silently overwrote any existing file
		// at the destination, ignoring the user's overwrite/skip/rename setting.
		resolved, skip := m.applyConflictPolicy(job)
		if skip {
			log.Printf("skipping %s: a file already exists and the conflict policy is 'skip'", res.url)
			continue
		}
		job.FileName = resolved

		// Tell the user right away when the destination cannot hold the file: the
		// job is created already waiting for space (and resumes by itself when some
		// is freed) rather than failing a moment after it starts.
		if totalSize > 0 {
			dest := PrepareOutputPath(*m.opt, job.FileName, job.URL, job.ContentType)
			if perr := PreflightDiskSpace(filepath.Dir(dest), totalSize); perr != nil {
				job.OutputPath = dest
				job.Status = StatusError
				job.Error = perr
			} else if m.finishedSame(job.FileName, totalSize) {
				job.OutputPath = dest
				job.Status = StatusError
				job.Error = fmt.Errorf("same file already finished")
			}
		}

		newJobs = append(newJobs, job)
	}

	if len(newJobs) == 0 {
		return nil, fmt.Errorf("no valid jobs could be created from %d URLs", len(toHead))
	}

	// 5. Add all new jobs atomically
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, job := range newJobs {
		m.jobs[job.ID] = job
		m.urls[job.URL] = job.ID
	}
	m.saveToDiskLocked()

	return newJobs, nil
}

// applyConflictPolicy resolves the configured file-conflict policy against a new
// job's would-be final output path. It returns the base file name to use and
// skip=true when the policy is "skip" and a file already exists at the
// destination. It removes nothing: "overwrite" keeps the name and lets the final
// write/move replace the file; "rename" picks a free "name (n).ext"; "skip"
// drops the job. Called only for brand-new jobs (no partial of their own yet),
// so an existing file is always a genuine conflict with a different download.
func (m *JobManager) applyConflictPolicy(job *Job) (fileName string, skip bool) {
	var s config.Setting
	_ = s.LoadSettingMetadata()

	opt := *m.opt
	if d := job.GetDestPath(); d != "" {
		opt.Out = d
	}
	dest := PrepareOutputPath(opt, job.FileName, job.URL, job.ContentType)
	if !filesystem.IsFileExists(dest) {
		return job.FileName, false
	}
	switch s.FileConflict {
	case "skip":
		return "", true
	case "overwrite":
		return job.FileName, false
	default: // "rename" / anything else (validated to "rename" in config)
		return filepath.Base(uniquePath(dest)), false
	}
}

func (m *JobManager) extractFileName(rawURL string, info *HeaderInfo) string {
	if info.ContentDisposition != "" {
		_, params, err := mime.ParseMediaType(info.ContentDisposition)
		if err == nil {
			if name := params["filename"]; name != "" {
				return name
			}
		}
	}
	if name := format.ExtractFileNameFromURL(rawURL); name != "" {
		return name
	}
	if name := format.CleanFileName(rawURL); name != "" && name != "/" {
		return name
	}
	return "downloaded.file"
}

func (m *JobManager) GetJob(id string) (*Job, bool) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	job, ok := m.jobs[id]
	if ok && job.IsPendingDelete() {
		return nil, false // hidden until the delete is undone or finalized
	}
	return job, ok
}

func (m *JobManager) GetAllJobs() []*Job {
	m.mu.RLock()
	defer m.mu.RUnlock()
	jobs := make([]*Job, 0, len(m.jobs))
	for _, j := range m.jobs {
		if j.IsPendingDelete() {
			continue
		}
		jobs = append(jobs, j)
	}

	sort.Slice(jobs, func(i, j int) bool {
		if statusPriority[jobs[i].Status] != statusPriority[jobs[j].Status] {
			return statusPriority[jobs[i].Status] < statusPriority[jobs[j].Status]
		}

		return utils.TimeCompare(jobs[i].CreatedAt, jobs[j].CreatedAt)
	})

	return jobs
}

func (m *JobManager) CheckJobExists(ctx context.Context, jobID string) bool {
	m.mu.Lock()
	_, exists := m.jobs[jobID]
	if !exists {
		return false
	}
	m.mu.Unlock()
	return true
}

// StartJob enqueues a pending/paused job on the priority scheduler. The actual
// download is launched by the single dispatcher goroutine once a concurrency
// slot is free (highest priority first). It returns once the job is queued; the
// ctx argument is accepted for API compatibility but the dispatch is async.
func (m *JobManager) StartJob(ctx context.Context, jobID string) error {
	m.mu.Lock()
	job, exists := m.jobs[jobID]
	if !exists {
		m.mu.Unlock()
		return fmt.Errorf("job %s not found", jobID)
	}
	if job.IsPendingDelete() {
		m.mu.Unlock()
		return fmt.Errorf("job %s not found", jobID)
	}
	if s := job.GetStatus(); s != StatusPending && s != StatusPaused {
		m.mu.Unlock()
		return fmt.Errorf("job %s is already %s", jobID, s)
	}
	// Mark pending so the dispatcher's eligibility re-check passes when the slot
	// opens. The dispatcher flips it to running just before launching.
	job.SetStatus(StatusPending)
	job.SetInterrupted(false) // started again: no longer awaiting recovery
	job.SetNightPaused(false)
	priority := job.GetPriority()
	m.mu.Unlock()
	m.requestSave()

	m.fin.activity()
	m.reconnectGaveUp.Delete(jobID)
	m.sched.Submit(jobID, scheduler.ParsePriority(normalizePriority(priority)))
	return nil
}

// runDownload executes a single job. release frees the scheduler's concurrency
// slot; it is invoked as soon as the transfer finishes (before slow
// post-completion side effects such as desktop notifications) so a blocked
// notification cannot starve the gate. The job is already marked running by the
// dispatcher before this is called.
func (m *JobManager) runDownload(ctx context.Context, jobID string, cancel context.CancelFunc, release func()) {
	defer cancel()

	m.mu.RLock()
	job := m.jobs[jobID]
	m.mu.RUnlock()
	if job == nil {
		return
	}

	est := &speedEstimator{}
	var lastPublish time.Time
	const progressPublishInterval = 200 * time.Millisecond // ~5 frames/sec

	progressFn := func(downloaded, total int64) {
		now := time.Now()

		// Speed is sampled over a real time window (see speedEstimator). The engine
		// fires this callback on every buffer from every segment, so the old
		// per-callback delta — divided by the microseconds between two bursty
		// callbacks — produced phantom hundreds-of-MB/s readings on an otherwise
		// ~8 MB/s download. Keep the job's stored speed fresh on every call so the
		// polled stats endpoint sees it even between published frames.
		smoothSpeed := est.sample(downloaded, now)
		job.SetSpeed(smoothSpeed)

		// Throttle SSE progress frames to ~5/sec. This callback fires hundreds of
		// times/sec on a fast download; the frontend interpolates the bar between
		// frames, so a steady ~200ms cadence looks just as smooth at a fraction of
		// the CPU/IPC cost. The terminal 100% frame is always sent so the bar
		// reliably lands on complete.
		done := total > 0 && downloaded >= total
		if !done && !lastPublish.IsZero() && now.Sub(lastPublish) < progressPublishInterval {
			return
		}
		lastPublish = now

		var eta int64
		if smoothSpeed > 0 && total > 0 {
			remaining := total - downloaded
			if remaining > 0 {
				eta = int64(float64(remaining) / smoothSpeed)
			}
		}

		update := dto.ProgressUpdate{
			JobID:      jobID,
			Downloaded: downloaded,
			TotalSize:  total,
			Speed:      smoothSpeed,
			Status:     job.GetStatus(),
			Progress:   progressPercent(downloaded, total),
			ETA:        eta,
		}
		m.publishProgress(update)
	}

	// Build the effective per-download options: start from the manager's global
	// options (governor, parallelism, out dir, speed limit) and overlay the
	// per-job fields threaded from the create/batch request (checksum, category).
	m.mu.RLock()
	effectiveOpt := *m.opt
	m.mu.RUnlock()
	if cs := job.GetChecksum(); cs != "" {
		effectiveOpt.Checksum = cs
		effectiveOpt.ChecksumAlgo = job.GetChecksumAlgo()
	}
	if cat := job.GetCategory(); cat != "" {
		effectiveOpt.Categorize = true
		effectiveOpt.Category = cat
	} else if effectiveOpt.Categorize {
		// Global categorize-on (no explicit per-job category): keep auto-detect.
		effectiveOpt.Category = ""
	}
	m.applyJobOptions(&effectiveOpt, job)

	// Trace the settings this download actually ran with. Every existing DebugLog
	// call sits on an unusual branch (resume, categorize failure, changed remote),
	// so turning log_level to "debug" for a bug report produced an EMPTY
	// debug.log for an ordinary download — useless to whoever asked for it. These
	// two lines make the trace answer the first question a maintainer has: which
	// options were in force, and how did it end. No-op when debug is off.
	DebugLog(fmt.Sprintf("start job=%s url=%s out=%s connections=%d limit=%dkB/s retries=%d verify=%v tempdir=%q categorize=%v",
		jobID, RedactURL(job.GetURL()), effectiveOpt.Out, effectiveOpt.Connections, effectiveOpt.SpeedLimit,
		effectiveOpt.MaxRetries, effectiveOpt.VerifyIntegrity, effectiveOpt.TempDir, effectiveOpt.Categorize))

	var err error
	if isScpJob(job) {
		err = m.runScp(ctx, job, progressFn)
	} else if job.IsVideo() {
		err = m.runVideo(ctx, effectiveOpt, job, progressFn)
	} else {
		err = DownloadSegmented(ctx, effectiveOpt, job, progressFn)
	}
	job.SetAllowBlockedPage(false) // the override applies to one run only
	if cerr := m.settleChecksum(ctx, job, effectiveOpt, err); err == nil {
		err = cerr
	}

	m.mu.Lock()
	if ctx.Err() == context.Canceled {
		job.SetStatus(StatusPaused)
	} else if err == nil {
		job.SetStatus(StatusCompleted)
		job.SetCompletedAt(time.Now())
	} else {
		log.Println("ERROR STARTING: ", redactErr(err))
		err = classifyDiskFull(err, job)
		job.SetStatus(StatusError)
		job.SetError(err)
		// KeepPartialOnFailure governs ONLY the failure path: when it is off, a
		// failed download's partial data + resume sidecar are discarded so a stale,
		// possibly-corrupt partial is not left around. When on (the default), the
		// partial is kept so the user can resume/repair. A pause/cancel above is not
		// a failure and always keeps the partial.
		// A full disk is waiting for space, not a broken download: the partial and
		// its sidecar are exactly what the auto-resume will continue from.
		if _, full := AsDiskFull(err); !full && !effectiveOpt.KeepPartialOnFailure && !keepsFileOnFailure(err) {
			removeJobPartials(job, job.GetOutputPath())
		}
	}
	downloaded := job.GetDownloaded()
	totalSize := job.GetTotalSize()
	finalStatus := job.GetStatus()
	m.mu.Unlock()

	if err != nil {
		DebugLog(fmt.Sprintf("end   job=%s status=%s %d/%d bytes error=%s", jobID, finalStatus, downloaded, totalSize, redactErr(err)))
	} else {
		DebugLog(fmt.Sprintf("end   job=%s status=%s %d/%d bytes", jobID, finalStatus, downloaded, totalSize))
	}

	finalUpdate := dto.ProgressUpdate{
		JobID:      jobID,
		Downloaded: downloaded,
		TotalSize:  totalSize,
		Speed:      0,
		Status:     finalStatus,
		Progress:   progressPercent(downloaded, totalSize),
		ETA:        0,
	}
	finalUpdate.ChecksumStatus, finalUpdate.ChecksumResultAlgo, _ = job.GetChecksumResult()
	if err != nil && finalStatus == StatusError {
		finalUpdate.Error = err.Error()
		finalUpdate.ErrorCode, finalUpdate.Retryable = job.GetErrorCode()
		if df, ok := AsDiskFull(err); ok {
			finalUpdate.ErrorCode = ErrorCodeDiskFull
			finalUpdate.NeededBytes, finalUpdate.FreeBytes, finalUpdate.DiskPath = df.NeededBytes, df.FreeBytes, df.Path
		}
	}
	m.publishProgress(finalUpdate)

	// The transfer is done — free the scheduler slot now so the next queued job
	// can start immediately, before the (potentially slow / blocking) post-
	// completion side effects below (disk persist, OS notification, auto-open).
	if release != nil {
		release()
	}

	m.saveToDisk()

	m.onJobFinished(job)

	fireTestCompletionHook(jobID)
}

// ResumeInterruptedJobs re-queues jobs that were running or queued when the
// previous session ended (exit, crash, power loss) and returns how many it
// started. LoadJobsFromDisk loads those as paused with the Interrupted flag; only
// flagged jobs are resumed. A job the user paused by hand is never flagged, so it
// stays paused.
//
// It is the AutoResumeOnLaunch hook; the caller (server startup) gates it on the
// setting. The partial data on disk + the resume sidecar make this a real resume,
// not a restart-from-zero. Safe to call once on launch.
func (m *JobManager) ResumeInterruptedJobs(ctx context.Context) int {
	nightOn := m.nightPlanSnapshot().Enabled
	m.mu.RLock()
	var toResume []string
	for id, job := range m.jobs {
		if job.GetStatus() == StatusPaused && job.GetInterrupted() && !job.IsPendingDelete() {
			toResume = append(toResume, id)
		}
	}
	m.mu.RUnlock()

	resumed := 0
	for _, id := range toResume {
		// Night-queue jobs belong to the night window: flag them for it instead
		// of starting now. Inside the window the NightController starts them on
		// its first tick; outside they stay paused.
		if job, ok := m.GetJob(id); nightOn && ok && job.GetNightQueue() {
			job.SetNightPaused(true)
			job.SetInterrupted(false)
			continue
		}
		// StartJob accepts paused jobs, clears the Interrupted flag and enqueues.
		if err := m.StartJob(ctx, id); err != nil {
			log.Printf("resume on launch: %s: %v", id, err)
			continue
		}
		resumed++
	}
	return resumed
}

// effectiveOptsForJob builds the per-download Options for a job the same way
// runDownload does: start from the manager's global Options (out dir, governor,
// connections, reliability settings) and overlay the job's per-job fields
// (checksum/algo, category). Used by verify/repair so they resolve the same
// output path + segment plan + validators a normal download would.
func (m *JobManager) effectiveOptsForJob(job *Job) Options {
	m.mu.RLock()
	opt := *m.opt
	m.mu.RUnlock()
	if cs := job.GetChecksum(); cs != "" {
		opt.Checksum = cs
		opt.ChecksumAlgo = job.GetChecksumAlgo()
	}
	if cat := job.GetCategory(); cat != "" {
		opt.Categorize = true
		opt.Category = cat
	}
	m.applyJobOptions(&opt, job)
	if opt.Downloader == nil {
		opt.Downloader = NewDownloader(opt.UserAgent, opt.Referer)
	}
	return opt
}

// VerifyJob runs an integrity check on a (typically completed) job and returns
// the result. It never mutates the file. deep forces a network re-validation
// (re-HEAD to confirm the source still matches). Returns ErrNotFound if the job
// is unknown so the handler can map it to 404.
func (m *JobManager) VerifyJob(ctx context.Context, id string, deep bool) (VerifyResult, error) {
	m.mu.RLock()
	job, ok := m.jobs[id]
	m.mu.RUnlock()
	if !ok {
		return VerifyResult{}, fmt.Errorf("job %s not found: %w", id, ErrNotFound)
	}
	if job.IsVideo() {
		return VerifyResult{}, errVideoUnsupported("verify")
	}
	opt := m.effectiveOptsForJob(job)
	return VerifyFile(ctx, opt, job, deep)
}

// RepairJob verifies a job and re-fetches only the bad/missing segments. When
// segments is nil it first runs VerifyFile to localize the damage, then repairs
// exactly those segments; an already-good job is a fast no-op re-verify. The job
// transitions running -> (repair) -> completed/error around the repair so the UI
// reflects progress. It is idempotent and safe on a completed job. Returns the
// post-repair VerifyResult. Returns ErrNotFound for an unknown job and ErrConflict
// if the job is actively downloading (pause it first).
func (m *JobManager) RepairJob(ctx context.Context, id string, segments []int) (VerifyResult, error) {
	m.mu.RLock()
	job, ok := m.jobs[id]
	m.mu.RUnlock()
	if !ok {
		return VerifyResult{}, fmt.Errorf("job %s not found: %w", id, ErrNotFound)
	}
	if job.IsVideo() {
		return VerifyResult{}, errVideoUnsupported("repair")
	}
	if job.GetStatus() == StatusRunning {
		return VerifyResult{}, fmt.Errorf("job %s is downloading; pause it before repair: %w", id, ErrConflict)
	}

	opt := m.effectiveOptsForJob(job)

	// Localize damage when the caller did not specify segments.
	if segments == nil {
		res, err := VerifyFile(ctx, opt, job, false)
		if err != nil {
			return VerifyResult{}, err
		}
		if res.Ok {
			// Nothing to repair; report the clean verdict (idempotent no-op).
			return res, nil
		}
		segments = res.BadSegments
	}

	prevStatus := job.GetStatus()
	job.SetStatus(StatusRunning)
	job.SetError(nil)

	if err := RepairFile(ctx, opt, job, segments); err != nil {
		// Restore a terminal status on failure so the card doesn't get stuck running.
		job.SetStatus(StatusError)
		job.SetError(err)
		m.saveToDisk()
		return VerifyResult{}, err
	}

	// Re-verify after the repair to confirm the file is now whole.
	res, err := VerifyFile(ctx, opt, job, false)
	if err != nil {
		job.SetStatus(StatusError)
		job.SetError(err)
		m.saveToDisk()
		return VerifyResult{}, err
	}
	if res.Ok {
		job.SetStatus(StatusCompleted)
		job.SetCompletedAt(time.Now())
	} else {
		// Still bad after a repair pass: surface it rather than claim success.
		job.SetStatus(prevStatus)
	}
	m.saveToDisk()
	return res, nil
}

func (m *JobManager) StartAllJobs(ctx context.Context) {
	batchID := fmt.Sprintf("batch_%d", time.Now().UnixNano())
	var eligibleJobs []*Job
	m.mu.RLock()

	for _, job := range m.jobs {
		if s := job.GetStatus(); (s == StatusPending || s == StatusPaused) && !job.IsPendingDelete() {
			eligibleJobs = append(eligibleJobs, job)
		}
	}
	m.mu.RUnlock()

	m.batchMu.Lock()
	m.batchCounters[batchID] = int32(len(eligibleJobs))
	m.batchMu.Unlock()

	// Submit higher-priority jobs first; fall back to the configured sort within
	// the same priority level. The scheduler also orders by priority, but a
	// deterministic Submit order keeps FIFO-within-a-level behavior predictable.
	sort.SliceStable(eligibleJobs, func(i, j int) bool {
		pi, pj := priorityRank(eligibleJobs[i].GetPriority()), priorityRank(eligibleJobs[j].GetPriority())
		if pi != pj {
			return pi > pj
		}
		if m.sortBy == "created_at" {
			return utils.TimeCompare(eligibleJobs[i].GetCreatedAt(), eligibleJobs[j].GetCreatedAt())
		}

		return eligibleJobs[i].GetFileName() < eligibleJobs[j].GetFileName()
	})

	for _, job := range eligibleJobs {
		job.BatchID = batchID
		m.StartJob(ctx, job.ID)
	}
}

// SetSpeedLimit updates the global download speed limit (KB/s, 0 = unlimited)
// stored on the manager's Options. When a SpeedGovernor is attached (the desktop
// server path), the schedule controller calls Governor.SetLimitKBps so running
// downloads pick up the new limit live; new downloads always read this value.
func (m *JobManager) SetSpeedLimit(kbps int) {
	if kbps < 0 {
		kbps = 0
	}
	m.mu.Lock()
	m.opt.SpeedLimit = kbps
	m.mu.Unlock()
}

// SetMax adjusts the maximum number of concurrent downloads at runtime. It is a
// passthrough to the scheduler; n is clamped to >= 1 by the scheduler.
func (m *JobManager) SetMax(n int) {
	if n < 1 {
		n = 1
	}
	m.mu.Lock()
	m.opt.Parallel = n
	m.mu.Unlock()
	m.sched.SetMax(n)
}

// SetConnections updates the per-download parallel connection (segment) count
// used for NEW downloads; already-running downloads keep their existing segment
// plan (changing it mid-flight would invalidate the resume sidecar). n is clamped
// to [1, maxConnections]; 1 means single-stream.
func (m *JobManager) SetConnections(n int) {
	if n < 1 {
		n = 1
	}
	if n > maxConnections {
		n = maxConnections
	}
	m.mu.Lock()
	m.opt.Connections = n
	m.mu.Unlock()
}

// SetReliabilityOptions updates the reliability/UX engine options (integrity
// verification, retry backoff base, temp dir, keep-partial-on-failure) on the
// live manager so a settings change applies to the NEXT download without an app
// restart. Already-running downloads keep the options they started with.
func (m *JobManager) SetReliabilityOptions(verifyIntegrity bool, retryBackoffSec int, tempDir string, keepPartialOnFailure bool) {
	m.mu.Lock()
	m.opt.VerifyIntegrity = verifyIntegrity
	m.opt.RetryBackoffSec = retryBackoffSec
	m.opt.TempDir = tempDir
	m.opt.KeepPartialOnFailure = keepPartialOnFailure
	m.mu.Unlock()
}

// ApplySettings pushes EVERY live-tunable persisted setting onto the running
// manager, so a change made in the settings UI takes effect on the next download
// instead of at the next app launch.
//
// Before this existed only Connections and the four reliability options were
// forwarded: the download directory, global speed limit, parallel-download
// count, retry count, silent flag, auto-organize master switch, proxy and SSRF
// guard all persisted correctly, were shown correctly in the UI, and were then
// ignored by the engine until a restart.
//
// Already-running downloads keep the options they started with (changing the
// segment plan or output path mid-flight would invalidate the resume sidecar);
// the shared SpeedGovernor is the exception — it is read per Read, so a new
// speed limit applies to in-flight transfers immediately.
func (m *JobManager) ApplySettings(s config.Setting) {
	parallel := s.MaxParallel
	if parallel < 1 {
		parallel = 1
	}
	connections := s.Connections
	if connections < 1 {
		connections = defaultConnections
	}
	if connections > maxConnections {
		connections = maxConnections
	}
	retries := s.MaxRetries
	if retries < 0 {
		retries = 0
	}
	// Honour an active bandwidth window: a plain settings save must not blow away
	// the tighter limit the schedule controller has in force right now.
	limit := EffectiveSpeedLimitKBps(s, time.Now())

	m.mu.Lock()
	m.opt.SpeedLimit = limit
	m.opt.Out = s.OutDir
	m.opt.Parallel = parallel
	m.opt.Connections = connections
	m.opt.MaxRetries = retries
	m.opt.Silent = s.Silent
	m.opt.VerifyIntegrity = s.VerifyIntegrity
	m.opt.RetryBackoffSec = s.RetryBackoffSec
	m.opt.TempDir = s.TempDir
	m.opt.KeepPartialOnFailure = s.KeepPartialOnFailure
	// Auto-organize master switch. Without this, EnableCategories + rules were
	// persisted and listed in the UI but finalizeCategorize never ran, because
	// opt.Categorize was only ever set for a job with an explicit per-job category.
	m.opt.Categorize = s.EnableCategories
	m.config = s

	governor := m.opt.Governor
	// Rebuild the HTTP transport only when the proxy or the SSRF guard actually
	// changed — NewDownloader reads both from the settings file it is built from.
	transportChanged := !m.transportApplied ||
		m.appliedProxy != s.Proxy ||
		m.appliedBlockPrivate != s.BlockPrivateHosts
	if transportChanged {
		m.opt.Downloader = NewDownloader(m.opt.UserAgent, m.opt.Referer)
		m.appliedProxy = s.Proxy
		m.appliedBlockPrivate = s.BlockPrivateHosts
		m.transportApplied = true
	}
	m.mu.Unlock()

	// Outside the lock: the scheduler has its own mutex, the governor is
	// lock-free, and the debug sink takes its own.
	m.sched.SetMax(parallel)
	m.inhibitor.Load().SetEnabled(s.PreventSleep)
	if governor != nil {
		governor.SetLimitKBps(limit)
	}
	// Verbose tracing follows log_level live, so switching to "debug" for a bug
	// report starts writing debug.log without an app restart.
	if err := SetDebugLogging(s.LogLevel == debugLogLevel); err != nil {
		log.Printf("could not apply log level %q: %v", s.LogLevel, err)
	}
}

// SetSleepInhibitor installs the wake-lock used while downloads run. Call once
// at startup, before downloads begin; nil disables it.
func (m *JobManager) SetSleepInhibitor(in *power.Inhibitor) { m.inhibitor.Store(in) }

// Shutdown stops the dispatcher and closes the scheduler. It cancels the
// dispatch context (waking a blocked Next), closes the scheduler (so no further
// Submit/Next succeed), and waits for the dispatcher goroutine to exit. In-flight
// downloads continue under their own contexts; callers that want to stop them
// should PauseAllJobs first. Shutdown is idempotent and safe to call once on app
// exit.
func (m *JobManager) Shutdown() {
	m.shutdownOnce.Do(func() {
		m.stopDeleteTimers()
		if m.stopSaves() {
			m.saveToDisk() // flush a persist still waiting on its debounce
		}
		m.dispatchCancel()
		m.sched.Close()
		m.dispatchWG.Wait()
	})
}

// GracefulShutdown is the quit path: it stops the dispatcher, pauses every
// running job, flags running and queued jobs Interrupted (so resume-on-launch
// restarts them), waits for the download goroutines to flush their segment
// sidecars, and persists jobs.json. It returns when done or when ctx expires,
// whichever is first; in the latter case jobs.json is still written, with the
// stragglers flagged, so nothing is lost. A job the user paused by hand or that
// already finished is left untouched.
func (m *JobManager) GracefulShutdown(ctx context.Context) {
	defer m.inhibitor.Load().Close() // let the system sleep again on quit
	m.fin.cancel()
	// No new downloads may start from here on (also flushes a pending save).
	m.Shutdown()

	var flagged []*Job
	m.mu.Lock()
	for _, job := range m.jobs {
		switch job.GetStatus() {
		case StatusRunning:
			job.SetInterrupted(true)
			if job.GetNightQueue() && m.config.NightPlan.Enabled {
				job.SetNightPaused(true) // park for the next window, auto-resume or not
			}
			flagged = append(flagged, job)
			if cancel := job.GetCancelFunc(); cancel != nil {
				cancel()
			}
		case StatusPending:
			if job.GetStartAt().After(time.Now()) {
				continue // waiting on its schedule, not interrupted
			}
			if job.GetNightQueue() && m.config.NightPlan.Enabled {
				job.SetStatus(StatusPaused) // waiting on the night window
				job.SetNightPaused(true)
				continue
			}
			job.SetStatus(StatusPaused)
			job.SetInterrupted(true)
			flagged = append(flagged, job)
		}
	}
	m.mu.Unlock()

	done := make(chan struct{})
	go func() { m.runWG.Wait(); close(done) }()
	select {
	case <-done:
	case <-ctx.Done():
		log.Println("shutdown: deadline reached before every download paused")
	}

	// A job that finished (or failed) while we waited is not awaiting recovery.
	for _, job := range flagged {
		if st := job.GetStatus(); st == StatusCompleted || st == StatusError {
			job.SetInterrupted(false)
		}
	}
	m.saveToDisk()
}

// RunPeriodicPersist writes jobs.json every interval while a download is active,
// so a crash or power loss costs at most one interval of progress metadata. It
// blocks until ctx is done; run it in a goroutine.
func (m *JobManager) RunPeriodicPersist(ctx context.Context, interval time.Duration) {
	t := time.NewTicker(interval)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			m.mu.RLock()
			active := false
			for _, j := range m.jobs {
				if st := j.GetStatus(); st == StatusRunning || st == StatusPending {
					active = true
					break
				}
			}
			m.mu.RUnlock()
			if active {
				m.saveToDisk()
			}
		}
	}
}

func (m *JobManager) PauseJob(jobID string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	job, exists := m.jobs[jobID]
	if !exists {
		return fmt.Errorf("job %s not found", jobID)
	}
	if job.GetStatus() != StatusRunning {
		return fmt.Errorf("job %s is not running", jobID)
	}
	if cancel := job.GetCancelFunc(); cancel != nil {
		cancel()
	}

	return nil
}

// normalizePriority maps any input to one of the three valid levels, defaulting
// to "normal". Validation of client input happens at the API edge (dto layer);
// this is the engine-side safety net.
func normalizePriority(p string) string {
	switch strings.ToLower(strings.TrimSpace(p)) {
	case "low":
		return "low"
	case "high":
		return "high"
	default:
		return "normal"
	}
}

// priorityRank gives a sortable weight (higher = scheduled sooner).
func priorityRank(p string) int {
	switch normalizePriority(p) {
	case "high":
		return 2
	case "low":
		return 0
	default:
		return 1
	}
}

// SetJobPriority updates a job's scheduling priority. The new priority takes
// effect the next time the job is (re)started via StartAllJobs.
func (m *JobManager) SetJobPriority(id, priority string) error {
	m.mu.Lock()
	job, ok := m.jobs[id]
	if !ok {
		m.mu.Unlock()
		return fmt.Errorf("job %s not found: %w", id, ErrNotFound)
	}
	job.SetPriority(normalizePriority(priority))
	m.mu.Unlock()
	m.saveToDisk()
	return nil
}

// RetryJob restarts a failed/paused job. Any partial progress on disk is
// preserved, so the retry resumes rather than re-downloading from zero. A
// running job is a conflict (pause it first).
func (m *JobManager) RetryJob(ctx context.Context, id string) error {
	m.mu.Lock()
	job, ok := m.jobs[id]
	if !ok {
		m.mu.Unlock()
		return fmt.Errorf("job %s not found: %w", id, ErrNotFound)
	}
	if job.GetStatus() == StatusRunning {
		m.mu.Unlock()
		return fmt.Errorf("job %s is already running: %w", id, ErrConflict)
	}
	job.SetError(nil)
	job.SetStatus(StatusPending)
	m.mu.Unlock()

	return m.StartJob(ctx, id)
}

// DownloadAnyway restarts a job that stopped on a block page and lets exactly
// that run write an HTML response. The override is cleared when the run ends.
func (m *JobManager) DownloadAnyway(ctx context.Context, id string) error {
	m.mu.Lock()
	job, ok := m.jobs[id]
	if !ok {
		m.mu.Unlock()
		return fmt.Errorf("job %s not found: %w", id, ErrNotFound)
	}
	if job.GetStatus() == StatusRunning {
		m.mu.Unlock()
		return fmt.Errorf("job %s is already running: %w", id, ErrConflict)
	}
	job.SetAllowBlockedPage(true)
	m.mu.Unlock()
	return m.RetryJob(ctx, id)
}

func (m *JobManager) PauseAllJobs() error {
	m.mu.Lock()
	defer m.mu.Unlock()

	for _, job := range m.jobs {
		if cancel := job.GetCancelFunc(); cancel != nil {
			cancel()
		}
	}
	return nil
}

func (m *JobManager) Subscribe(jobID string) <-chan dto.ProgressUpdate {
	m.subMu.Lock()
	defer m.subMu.Unlock()
	ch := make(chan dto.ProgressUpdate, 10)
	m.subscribers[jobID] = append(m.subscribers[jobID], ch)
	return ch
}

func (m *JobManager) UnSubscribe(jobID string, ch <-chan dto.ProgressUpdate) {
	m.subMu.Lock()
	defer m.subMu.Unlock()
	subscribers := m.subscribers[jobID]
	for i, sub := range subscribers {
		if sub == ch {
			m.subscribers[jobID] = append(subscribers[:i], subscribers[i+1:]...)
			break
		}
	}

	if len(m.subscribers[jobID]) == 0 {
		delete(m.subscribers, jobID)
	}
}

func (m *JobManager) SubscribeAll() <-chan dto.ProgressUpdate {
	m.subMu.Lock()
	defer m.subMu.Unlock()
	ch := make(chan dto.ProgressUpdate, 20)
	m.allSubscribers = append(m.allSubscribers, ch)
	return ch
}

func (m *JobManager) UnSubscribeAll(ch <-chan dto.ProgressUpdate) {
	m.subMu.Lock()
	defer m.subMu.Unlock()
	for i, sub := range m.allSubscribers {
		if sub == ch {
			m.allSubscribers = append(m.allSubscribers[:i], m.allSubscribers[i+1:]...)
			close(sub)
			break
		}
	}
}

func (m *JobManager) publishProgress(update dto.ProgressUpdate) {
	m.subMu.RLock()
	defer m.subMu.RUnlock()
	for _, ch := range m.subscribers[update.JobID] {
		select {
		case ch <- update:
		default:
		}
	}

	// All Downloads
	for _, ch := range m.allSubscribers {
		select {
		case ch <- update:
		default:

		}
	}
}

func (m *JobManager) DeleteJob(jobID string) error {
	if jobID == "" {
		return fmt.Errorf("job id is not valid")
	}

	m.mu.Lock()
	job, exists := m.jobs[jobID]
	if !exists {
		m.mu.Unlock()
		return fmt.Errorf("job %s not found", jobID)
	}

	// Cancel an in-flight transfer first so we don't race the download goroutine
	// while removing its partial file (it would otherwise keep writing).
	if cancel := job.GetCancelFunc(); cancel != nil {
		cancel()
	}

	// An explicit delete always removes the on-disk partial + resume sidecar,
	// regardless of KeepPartialOnFailure (that flag only governs *failures*). A
	// completed download's final file is left in place — we only drop the resume
	// sidecar in that case (RemovePartialData removes the file too only if it is
	// still the partial; a finished file at the output path is the user's data, so
	// guard on status).
	outputPath := job.GetOutputPath()
	status := job.GetStatus()

	// Drop from the in-memory maps + URL index so a re-add isn't blocked by a stale
	// dedup entry.
	delete(m.jobs, jobID)
	delete(m.urls, job.URL)
	m.mu.Unlock()

	// Remove partial data outside the lock (disk I/O). A completed job keeps its
	// finished file; only its (usually already-removed) sidecar is cleaned.
	if status == StatusCompleted {
		removePartsMeta(outputPath)
	} else {
		removeJobPartials(job, outputPath)
	}

	// Persist the current in-memory set (the job was already removed from m.jobs
	// above) — same path as every other mutation. The old DeleteJobFromDisk
	// re-read jobs.json and rewrote it with an inverted filter that kept ONLY the
	// deleted job, wiping all history on every single delete.
	m.saveToDisk()

	return nil
}

// shouldDeleteForFilter reports whether a job matches a delete filter.
//
//	"all"               -> every job
//	"completed"         -> StatusCompleted
//	"error" / "failed"  -> StatusError
//
// An unknown filter matches nothing (safer than nuking everything on a typo).
func shouldDeleteForFilter(job *Job, filter string) bool {
	switch filter {
	case "all":
		return true
	case "completed":
		return job.GetStatus() == StatusCompleted
	case "error", "failed":
		return job.GetStatus() == StatusError
	default:
		return false
	}
}

// DeleteJobsByFilter deletes all jobs matching the status filter ("all",
// "completed", "error"/"failed") atomically w.r.t. the scheduler:
//   - A targeted job that is still running is cancelled FIRST so deletion is safe
//     (the download goroutine stops writing before we remove its partial).
//   - Each deleted job's on-disk partial + resume sidecar are removed (an explicit
//     delete always removes partials, regardless of KeepPartialOnFailure, which
//     only governs failures). A completed job's finished file is kept; only its
//     resume sidecar is cleaned.
//   - The surviving set + the URL dedup index are rebuilt under the lock so a
//     concurrent dispatch sees a consistent map.
func (m *JobManager) DeleteJobsByFilter(filter string) error {
	if filter == "" {
		filter = "all"
	}

	m.mu.Lock()

	// Partition into deleted vs. remaining, cancelling running jobs that are being
	// deleted so they stop writing before we remove their partials.
	type partialTarget struct {
		job       *Job
		path      string
		completed bool
	}
	var toClean []partialTarget
	var remaining []*Job
	for _, job := range m.jobs {
		if shouldDeleteForFilter(job, filter) {
			if cancel := job.GetCancelFunc(); cancel != nil {
				cancel() // pause/cancel an in-flight transfer before deleting it
			}
			toClean = append(toClean, partialTarget{
				job:       job,
				path:      job.GetOutputPath(),
				completed: job.GetStatus() == StatusCompleted,
			})
			continue
		}
		remaining = append(remaining, job)
	}

	if err := PersistJobs(remaining); err != nil {
		m.mu.Unlock()
		return err
	}

	m.jobs = make(map[string]*Job, len(remaining))
	// Rebuild the URL dedup index from the surviving jobs. Previously this was
	// reset to an empty map and never repopulated, corrupting URL dedup so
	// re-adding a still-present URL would create a duplicate job.
	m.urls = make(map[string]string, len(remaining))
	for _, job := range remaining {
		m.jobs[job.ID] = job
		m.urls[job.URL] = job.ID
	}
	m.mu.Unlock()

	// Remove partials outside the lock (disk I/O). A completed job keeps its
	// finished file; only its sidecar is cleaned.
	for _, t := range toClean {
		if t.completed {
			removePartsMeta(t.path)
		} else {
			removeJobPartials(t.job, t.path)
		}
	}

	return nil
}

func (m *JobManager) onJobFinished(job *Job) {
	if job.BatchID != "" {
		m.batchMu.Lock()
		remaining := m.batchCounters[job.BatchID] - 1
		if remaining == 0 {
			delete(m.batchCounters, job.BatchID)
			m.batchMu.Unlock()
			m.handleBatchCompletion(job.BatchID, job)
		} else {
			m.batchCounters[job.BatchID] = remaining
			m.batchMu.Unlock()
		}
	} else {
		m.completionOperations(job)
	}

	// Global "when all downloads finish" action: only a download that ended on
	// its own counts (a user pause must never power the machine off).
	switch job.GetStatus() {
	case StatusCompleted:
		m.fin.noteCompleted()
		m.fin.evaluate()
	case StatusError:
		m.fin.evaluate()
	}
}

func (m *JobManager) handleBatchCompletion(batchID string, job *Job) {
	m.completionOperations(job)
	m.batchMu.Lock()
	delete(m.batchCounters, batchID)
	m.batchMu.Unlock()
}

func (m *JobManager) completionOperations(job *Job) {
	// Use a local snapshot of the settings: multiple downloads can finish
	// concurrently, so mutating shared manager state (m.config) here would race.
	var setting config.Setting
	setting.LoadSettingMetadata()

	if setting.PostDownload.AutoOpenDir {
		filesystem.OpenFolder(job.GetOutputPath())
	}

	// System power actions (quit / sleep / shut down) are deliberately NOT here:
	// this runs per job (or per batch), long before the rest of the queue is
	// done. They belong to the global finishAction, which waits for an empty queue.

	// Completion notifications are owned by the desktop poller (watchCompletions
	// in desktop.go), which fires one native, per-download, Silent-respecting
	// notification, and by the frontend (in-app sound). The duplicate beep +
	// notify that used to live here fired per job with a misleading "All Jobs
	// Finished" body (and a "Downlods" typo), so it has been removed.
}

func (m *JobManager) GetDashboardStats() DashboardStats {
	m.mu.RLock()
	defer m.mu.RUnlock()

	now := time.Now()
	todayStart := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())

	var active int
	var completedToday int
	var todayBytes int64
	var totalSpeed float64

	for _, job := range m.jobs {
		if job.IsPendingDelete() {
			continue
		}
		status := job.GetStatus()
		completedAt := job.GetCompletedAt()
		totalSize := job.GetTotalSize()
		speed := job.GetSpeed()

		if status == StatusRunning {
			active++
			totalSpeed += speed
		}

		if status == StatusCompleted && completedAt.After(todayStart) {
			completedToday++
			todayBytes += totalSize
		}
	}

	return DashboardStats{
		ActiveDownloads:   active,
		CompletedToday:    completedToday,
		DownloadedTodayGB: float64(todayBytes) / (1024 * 1024 * 1024),
		CurrentSpeedMBps:  totalSpeed / (1024 * 1024), // convert bytes/sec to MB/s
	}
}

// ActiveCount returns the number of currently-running jobs (used by the idle
// memory controller).
func (m *JobManager) ActiveCount() int {
	n := 0
	for _, j := range m.GetAllJobs() {
		if j.GetStatus() == StatusRunning {
			n++
		}
	}
	return n
}
