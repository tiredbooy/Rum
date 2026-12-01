package download

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// LinkLines returns the http(s) URLs in a text file, one per line.
func LinkLines(text string) []string {
	var out []string
	seen := map[string]bool{}
	for _, line := range strings.Split(text, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if !strings.HasPrefix(line, "http://") && !strings.HasPrefix(line, "https://") {
			continue
		}
		if seen[line] {
			continue
		}
		seen[line] = true
		out = append(out, line)
	}
	return out
}

// StartLinkWatch reads new .txt files in dir every 15 seconds and adds their links.
// A file is renamed to .imported after it is read, so it is not added twice.
func StartLinkWatch(ctx context.Context, dir string, add func([]string) error) {
	_ = os.MkdirAll(dir, 0o755)
	go func() {
		tick := time.NewTicker(15 * time.Second)
		defer tick.Stop()
		scanLinkDir(dir, add)
		for {
			select {
			case <-ctx.Done():
				return
			case <-tick.C:
				scanLinkDir(dir, add)
			}
		}
	}()
}

func scanLinkDir(dir string, add func([]string) error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	for _, e := range entries {
		name := e.Name()
		if e.IsDir() || !strings.HasSuffix(strings.ToLower(name), ".txt") {
			continue
		}
		path := filepath.Join(dir, name)
		b, err := os.ReadFile(path)
		if err != nil {
			continue
		}
		urls := LinkLines(string(b))
		if len(urls) > 0 && add != nil {
			if err := add(urls); err != nil {
				continue
			}
		}
		_ = os.Rename(path, path+".imported")
	}
}
