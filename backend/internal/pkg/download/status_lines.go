package download

// StatusLine is one row for the phone page.
type StatusLine struct {
	Name   string
	Detail string
}

// RunningLines lists active downloads for a read-only status page.
func (m *JobManager) RunningLines() []StatusLine {
	m.mu.RLock()
	defer m.mu.RUnlock()
	var out []StatusLine
	for _, j := range m.jobs {
		if j.GetStatus() != StatusRunning && j.GetStatus() != StatusPending {
			continue
		}
		name := j.GetFileName()
		if name == "" {
			name = j.GetURL()
		}
		out = append(out, StatusLine{Name: name, Detail: string(j.GetStatus())})
	}
	return out
}
