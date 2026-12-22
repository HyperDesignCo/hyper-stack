package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSnapshotsAreListedNewestFirstAndJunkIsIgnored(t *testing.T) {
	a, _ := newTestApp(t)
	dir := a.snapDir("shop")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, f := range []string{
		"20261201-090000.sql.gz", "20261222-101500-before-migration.sql.gz", "20261222-101500-before-migration-2.sql.gz",
		"notes.txt", "20261222-101500.sql.gz.part", "random.sql.gz",
	} {
		if err := os.WriteFile(filepath.Join(dir, f), []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	list := a.Snapshots("shop")
	var names []string
	for _, s := range list {
		names = append(names, s.Name)
	}
	want := "20261222-101500-before-migration-2,20261222-101500-before-migration,20261201-090000"
	if strings.Join(names, ",") != want {
		t.Fatalf("got %v", names)
	}
	if list[1].Label != "before-migration" || list[2].Created.Day() != 1 {
		t.Fatalf("parsed wrongly: %+v", list)
	}
	if got := a.Snapshots("nothing-here"); len(got) != 0 {
		t.Fatal(got)
	}
}

func TestSnapshotNamesCannotLeaveTheFolder(t *testing.T) {
	a, _ := newTestApp(t)
	for _, bad := range []string{"../../settings", "..\\x", "20261222-101500/../../x", ""} {
		if _, err := a.snapshotFile("shop", bad); err == nil {
			t.Errorf("%q was accepted", bad)
		}
	}
	if _, err := a.snapshotFile("shop", "20261222-101500"); err == nil || !strings.Contains(err.Error(), "no snapshot") {
		t.Fatalf("a missing snapshot must be reported: %v", err)
	}
}

func TestDeleteSnapshot(t *testing.T) {
	a, _ := newTestApp(t)
	f := filepath.Join(a.snapDir("shop"), "20261222-101500.sql.gz")
	_ = os.MkdirAll(filepath.Dir(f), 0o755)
	_ = os.WriteFile(f, []byte("x"), 0o644)
	if err := a.DeleteSnapshot("shop", "20261222-101500.sql.gz"); err != nil {
		t.Fatal(err)
	}
	if fileExists(f) {
		t.Fatal("still there")
	}
}
