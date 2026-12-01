package scp

import (
	"context"
	"testing"
)

func TestCopyRejectsBadInput(t *testing.T) {
	_, err := Copy(context.Background(), Request{User: "root;id", Host: "h", Path: "/a", Dir: t.TempDir()})
	if err == nil {
		t.Fatal("want error")
	}
}

func TestCopyBuildsScpArgs(t *testing.T) {
	dir := t.TempDir()
	var got []string
	old := run
	t.Cleanup(func() { run = old })
	run = func(_ context.Context, name string, args ...string) error {
		got = append([]string{name}, args...)
		return nil
	}
	dest, err := Copy(context.Background(), Request{
		User: "backup", Host: "nas.local", Path: "/var/backups/db.sql", Dir: dir,
	})
	if err != nil {
		t.Fatal(err)
	}
	if dest == "" || got[0] != "scp" || got[len(got)-2] != "backup@nas.local:/var/backups/db.sql" {
		t.Fatalf("dest %q args %v", dest, got)
	}
}
