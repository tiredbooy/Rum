package download

import (
	"context"
	"net/url"
	"os"
	"time"

	"github.com/google/uuid"
	"github.com/tiredbooy/Rum/backend/internal/pkg/scp"
)

// AddScpJob records an SSH copy in the download list. StartJob runs it.
func (m *JobManager) AddScpJob(user, host, path, dir string) (*Job, error) {
	raw, dest, err := scp.Prepare(scp.Request{User: user, Host: host, Path: path, Dir: dir})
	if err != nil {
		return nil, err
	}
	job := &Job{
		ID:         uuid.New().String(),
		URL:        raw,
		FileName:   fileBase(dest),
		OutputPath: dest,
		Status:     StatusPending,
		CreatedAt:  time.Now(),
	}
	m.mu.Lock()
	m.jobs[job.ID] = job
	m.urls[job.URL] = job.ID
	m.saveToDiskLocked()
	m.mu.Unlock()
	return job, nil
}

func isScpJob(job *Job) bool {
	return len(job.GetURL()) >= 6 && job.GetURL()[:6] == "scp://"
}

func fileBase(p string) string {
	for i := len(p) - 1; i >= 0; i-- {
		if p[i] == '/' || p[i] == '\\' {
			return p[i+1:]
		}
	}
	return p
}

func parseScpURL(raw string) (user, host, path string, err error) {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "scp" || u.User == nil || u.Hostname() == "" || u.Path == "" {
		return "", "", "", scp.ErrBad
	}
	return u.User.Username(), u.Hostname(), u.Path, nil
}

func (m *JobManager) runScp(ctx context.Context, job *Job, progress ProgressFunc) error {
	user, host, path, err := parseScpURL(job.GetURL())
	if err != nil {
		return err
	}
	total := scp.RemoteSize(ctx, user, host, path)
	if total > 0 {
		job.SetTotalSize(total)
	}
	dest := job.GetOutputPath()
	done := make(chan error, 1)
	go func() {
		_, err := scp.Copy(ctx, scp.Request{User: user, Host: host, Path: path, Dir: dirOf(dest)})
		done <- err
	}()
	tick := time.NewTicker(500 * time.Millisecond)
	defer tick.Stop()
	report := func() {
		st, err := os.Stat(dest)
		if err != nil {
			return
		}
		progress(st.Size(), job.GetTotalSize())
	}
	for {
		select {
		case err := <-done:
			report()
			return err
		case <-tick.C:
			report()
		case <-ctx.Done():
			return ctx.Err()
		}
	}
}

func dirOf(p string) string {
	for i := len(p) - 1; i >= 0; i-- {
		if p[i] == '/' || p[i] == '\\' {
			return p[:i]
		}
	}
	return "."
}
