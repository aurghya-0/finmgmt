package version

import (
	"strings"
	"testing"
)

func TestStringWithBuildMetadata(t *testing.T) {
	oldV, oldC, oldD := Version, Commit, Date
	t.Cleanup(func() { Version, Commit, Date = oldV, oldC, oldD })
	Version, Commit, Date = "1.2.3", "0123456789abcdef", "2026-12-22T10:00:00Z"

	if got, want := String(), "v1.2.3 (0123456, 2026-12-22)"; got != want {
		t.Errorf("String() = %q, want %q", got, want)
	}
}

func TestStringCommitOnly(t *testing.T) {
	oldV, oldC, oldD := Version, Commit, Date
	t.Cleanup(func() { Version, Commit, Date = oldV, oldC, oldD })
	Version, Commit, Date = "1.2.3", "abcdef123", ""

	if got, want := String(), "v1.2.3 (abcdef1)"; got != want {
		t.Errorf("String() = %q, want %q", got, want)
	}
}

func TestStringDateOnly(t *testing.T) {
	oldV, oldC, oldD := Version, Commit, Date
	t.Cleanup(func() { Version, Commit, Date = oldV, oldC, oldD })
	Version, Commit, Date = "1.2.3", "", "2026-12-22T10:00:00Z"

	if got, want := String(), "v1.2.3 (2026-12-22)"; got != want {
		t.Errorf("String() = %q, want %q", got, want)
	}
}

func TestStringDevelopment(t *testing.T) {
	oldV, oldC, oldD := Version, Commit, Date
	t.Cleanup(func() { Version, Commit, Date = oldV, oldC, oldD })
	Version, Commit, Date = "dev", "", ""

	got := String()
	if !strings.HasPrefix(got, "dev") {
		t.Errorf("String() = %q, want it to start with dev", got)
	}
}
