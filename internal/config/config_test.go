package config

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestDataDirOverride(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "custom")
	t.Setenv("FINMGMT_DIR", dir)

	got, err := DataDir()
	if err != nil {
		t.Fatal(err)
	}
	if got != dir {
		t.Errorf("DataDir() = %q, want %q", got, dir)
	}
	if fi, err := os.Stat(dir); err != nil || !fi.IsDir() {
		t.Fatalf("data dir not created: %v", err)
	}
	if runtime.GOOS != "windows" {
		fi, err := os.Stat(dir)
		if err != nil {
			t.Fatal(err)
		}
		if perm := fi.Mode().Perm(); perm != 0o700 {
			t.Errorf("data dir permissions = %o, want 700", perm)
		}
	}
}

func TestDBPathOverride(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("FINMGMT_DIR", dir)

	got, err := DBPath()
	if err != nil {
		t.Fatal(err)
	}
	if want := filepath.Join(dir, "finmgmt.db"); got != want {
		t.Errorf("DBPath() = %q, want %q", got, want)
	}
}

func TestDataDirDefault(t *testing.T) {
	home := t.TempDir()
	t.Setenv("FINMGMT_DIR", "")
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)

	got, err := DataDir()
	if err != nil {
		t.Fatal(err)
	}
	if want := filepath.Join(home, DirName); got != want {
		t.Errorf("DataDir() = %q, want %q", got, want)
	}
}
