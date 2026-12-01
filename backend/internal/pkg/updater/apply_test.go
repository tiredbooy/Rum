package updater

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestApplyAppImageReplacesRunningImage(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "Rum-2.0.0-x86_64.AppImage")
	dst := filepath.Join(dir, "Rum-current.AppImage")
	if err := os.WriteFile(src, []byte("new"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(dst, []byte("old"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("APPIMAGE", dst)

	var started []string
	old := startProcess
	t.Cleanup(func() { startProcess = old })
	startProcess = func(cmd *exec.Cmd) error {
		started = append([]string{}, cmd.Args...)
		return nil
	}

	restart, err := applyAppImage(src)
	if err != nil || !restart {
		t.Fatalf("apply: restart=%v err=%v", restart, err)
	}
	got, err := os.ReadFile(dst)
	if err != nil || string(got) != "new" {
		t.Fatalf("dst = %q, want new", got)
	}
	joined := strings.Join(started, " ")
	if !strings.Contains(joined, dst) || !strings.Contains(joined, dst+".old") {
		t.Fatalf("watcher = %q, want new and previous", joined)
	}
}

func TestApplyAppImageRunsDownloadWhenNotPacked(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "Rum-2.0.0-x86_64.AppImage")
	if err := os.WriteFile(src, []byte("new"), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("APPIMAGE", "")

	var started string
	old := startProcess
	t.Cleanup(func() { startProcess = old })
	startProcess = func(cmd *exec.Cmd) error {
		started = cmd.Path
		if started == "" && len(cmd.Args) > 0 {
			started = cmd.Args[0]
		}
		return nil
	}

	restart, err := applyAppImage(src)
	if err != nil || !restart {
		t.Fatalf("apply: restart=%v err=%v", restart, err)
	}
	if started != src {
		t.Fatalf("started %q, want %q", started, src)
	}
}

func TestApplyRejectsEmpty(t *testing.T) {
	if _, err := Apply(""); err == nil {
		t.Fatal("want error")
	}
}
