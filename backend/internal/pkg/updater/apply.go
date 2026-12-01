package updater

import (
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
)

// startProcess launches a detached process. Tests replace it.
var startProcess = func(cmd *exec.Cmd) error {
	return cmd.Start()
}

func start(name string, args ...string) error {
	if err := startProcess(newDetached(name, args...)); err != nil {
		return fmt.Errorf("%w: %v", ErrApply, err)
	}
	return nil
}

func newDetached(name string, args ...string) *exec.Cmd {
	cmd := exec.Command(name, args...)
	cmd.Stdin = nil
	cmd.Stdout = nil
	cmd.Stderr = nil
	detach(cmd)
	return cmd
}

func shellQuote(path string) string {
	return "'" + strings.ReplaceAll(path, "'", `'\''`) + "'"
}

func startWindowsSetup(path string) error {
	programFiles := os.Getenv("ProgramFiles")
	if programFiles == "" {
		programFiles = `C:\Program Files`
	}
	installed := programFiles + `\tiredbooy\Rum\Rum.exe`
	script := "start /wait \"\" \"" + path + "\" /S & start \"\" \"" + installed + "\""
	return start("cmd", "/C", script)
}

func lowerPath(path string) string {
	return strings.ToLower(path)
}

// Apply starts the verified installer. restart is true when Rum should quit
// so the new build can replace this process (Windows setup, Linux AppImage/deb).
func Apply(path string) (restart bool, err error) {
	if path == "" {
		return false, ErrNoAsset
	}
	n := lowerPath(path)
	switch {
	case runtime.GOOS == "windows" && strings.HasSuffix(n, ".exe"):
		return true, startWindowsSetup(path)
	case runtime.GOOS == "windows" && strings.HasSuffix(n, ".msi"):
		return true, start("msiexec", "/i", path)
	case strings.HasSuffix(n, ".appimage"):
		return applyAppImage(path)
	case strings.HasSuffix(n, ".deb"):
		return true, start("pkexec", "sh", "-c", "dpkg -i "+shellQuote(path)+" && /usr/bin/Rum")
	case strings.HasSuffix(n, ".dmg"), strings.HasSuffix(n, ".pkg"):
		return false, start("open", path)
	default:
		return false, fmt.Errorf("%w: unknown installer", ErrApply)
	}
}

func applyAppImage(src string) (bool, error) {
	if err := os.Chmod(src, 0o755); err != nil {
		return false, fmt.Errorf("%w: %v", ErrApply, err)
	}
	dst := os.Getenv("APPIMAGE")
	if dst == "" || sameFile(src, dst) {
		return true, start(src)
	}
	if err := replaceFile(src, dst); err != nil {
		return false, fmt.Errorf("%w: %v", ErrApply, err)
	}
	if err := os.Chmod(dst, 0o755); err != nil {
		return false, fmt.Errorf("%w: %v", ErrApply, err)
	}
	if ver := versionInName(filepath.Base(src)); ver != "" {
		_ = os.WriteFile(dst+".expected", []byte(ver+"\n"), 0o644)
	}
	return true, startWatched(dst, dst+".old")
}

func versionInName(name string) string {
	// Rum-1.2.3-x86_64.AppImage
	parts := strings.Split(name, "-")
	if len(parts) < 2 {
		return ""
	}
	ver := parts[1]
	for _, c := range ver {
		if (c < '0' || c > '9') && c != '.' {
			return ""
		}
	}
	if !strings.Contains(ver, ".") {
		return ""
	}
	return ver
}

// startWatched launches next. If it dies within a few seconds and previous
// exists, previous is started instead.
func startWatched(next, previous string) error {
	if _, err := os.Stat(previous); err != nil {
		return start(next)
	}
	script := shellQuote(next) + " & pid=$!; sleep 4; if kill -0 \"$pid\" 2>/dev/null; then exit 0; fi; exec " + shellQuote(previous)
	return start("sh", "-c", script)
}

func sameFile(a, b string) bool {
	ai, errA := os.Stat(a)
	bi, errB := os.Stat(b)
	if errA != nil || errB != nil {
		return a == b
	}
	return os.SameFile(ai, bi)
}

func replaceFile(src, dst string) error {
	tmp := dst + ".new"
	if err := copyFile(src, tmp); err != nil {
		return err
	}
	bak := dst + ".old"
	_ = os.Remove(bak)
	if err := os.Rename(dst, bak); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	if err := os.Rename(tmp, dst); err != nil {
		_ = os.Rename(bak, dst)
		_ = os.Remove(tmp)
		return err
	}
	return nil
}

func copyFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(dst, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o755)
	if err != nil {
		return err
	}
	_, copyErr := io.Copy(out, in)
	closeErr := out.Close()
	if copyErr != nil {
		_ = os.Remove(dst)
		return copyErr
	}
	if closeErr != nil {
		_ = os.Remove(dst)
		return closeErr
	}
	return nil
}
