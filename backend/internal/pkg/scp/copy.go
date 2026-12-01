// Package scp copies one remote file with the scp program and the user's keys.
package scp

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
)

var (
	userOK = regexp.MustCompile(`^[A-Za-z0-9._-]{1,32}$`)
	hostOK = regexp.MustCompile(`^[A-Za-z0-9.-]{1,253}$`)
	pathOK = regexp.MustCompile(`^/[A-Za-z0-9._/-]{1,512}$`)
	ErrBad = errors.New("invalid scp request")
)

type Request struct {
	User string
	Host string
	Path string
	Dir  string
}

// run is the scp invocation. Tests replace it.
var run = func(ctx context.Context, name string, args ...string) error {
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Stdin = nil
	out, err := cmd.CombinedOutput()
	if err != nil {
		msg := strings.TrimSpace(string(out))
		if msg == "" {
			msg = err.Error()
		}
		return errors.New(msg)
	}
	return nil
}

func (r Request) clean() (Request, string, error) {
	r.User = strings.TrimSpace(r.User)
	r.Host = strings.TrimSpace(r.Host)
	r.Path = strings.TrimSpace(r.Path)
	if !userOK.MatchString(r.User) || !hostOK.MatchString(r.Host) {
		return r, "", fmt.Errorf("%w: user or host", ErrBad)
	}
	if !pathOK.MatchString(r.Path) {
		return r, "", fmt.Errorf("%w: path", ErrBad)
	}
	base := filepath.Base(r.Path)
	if base == "." || base == "/" || base == "" {
		return r, "", fmt.Errorf("%w: path", ErrBad)
	}
	dir := strings.TrimSpace(r.Dir)
	if dir == "" {
		return r, "", fmt.Errorf("%w: folder", ErrBad)
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return r, "", err
	}
	dest := filepath.Join(dir, base)
	return r, dest, nil
}

// RemoteSize asks the server how big the file is. Zero means unknown.
func RemoteSize(ctx context.Context, user, host, path string) int64 {
	out, err := exec.CommandContext(ctx, "ssh",
		"-o", "BatchMode=yes",
		"-o", "ConnectTimeout=20",
		user+"@"+host,
		"stat -c %s "+path,
	).Output()
	if err != nil {
		return 0
	}
	n, err := strconvParse(strings.TrimSpace(string(out)))
	if err != nil || n < 0 {
		return 0
	}
	return n
}

func strconvParse(s string) (int64, error) {
	var n int64
	for _, c := range s {
		if c < '0' || c > '9' {
			return 0, errors.New("not a number")
		}
		n = n*10 + int64(c-'0')
	}
	return n, nil
}

// Prepare checks the request and returns the scp URL plus the local destination.
func Prepare(req Request) (rawURL, dest string, err error) {
	clean, dest, err := req.clean()
	if err != nil {
		return "", "", err
	}
	return "scp://" + clean.User + "@" + clean.Host + clean.Path, dest, nil
}

// Copy downloads one remote file into Dir. It uses BatchMode so a missing key fails
// instead of asking for a password.
func Copy(ctx context.Context, req Request) (string, error) {
	clean, dest, err := req.clean()
	if err != nil {
		return "", err
	}
	remote := clean.User + "@" + clean.Host + ":" + clean.Path
	err = run(ctx, "scp",
		"-o", "BatchMode=yes",
		"-o", "ConnectTimeout=20",
		"-o", "StrictHostKeyChecking=accept-new",
		remote,
		dest,
	)
	if err != nil {
		_ = os.Remove(dest)
		return "", err
	}
	return dest, nil
}
