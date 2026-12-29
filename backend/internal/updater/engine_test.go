package updater

import (
	"strings"
	"testing"
	"time"
)

func TestBackupAndPreviousNames(t *testing.T) {
	backup := backupContainerName("sonarr", time.Unix(0, 123456789))
	if !isInterruptedBackup(backup) {
		t.Fatalf("backup name must be detected: %q", backup)
	}
	if got := originalNameFromBackup(backup); got != "sonarr" {
		t.Fatalf("original = %q, want sonarr", got)
	}
	if got := previousContainerName("sonarr"); got != "sonarr__guard_prev" {
		t.Fatalf("previous = %q", got)
	}
	if isInterruptedBackup("sonarr__guard_prev") {
		t.Fatal("the stable previous container must not be treated as an interrupted backup")
	}
	if originalNameFromBackup("__guard_backup_1") != "" {
		t.Fatal("an empty original name must be rejected")
	}
}

func TestRestoreSuffix(t *testing.T) {
	if restoreSuffix(nil) != "" {
		t.Fatal("nil error must not add a suffix")
	}
	got := restoreSuffix(errTest("rename failed"))
	if !strings.Contains(got, "rename failed") {
		t.Fatalf("suffix = %q", got)
	}
}

type errTest string

func (e errTest) Error() string { return string(e) }

func TestSandboxBindOptions(t *testing.T) {
	cases := map[string]string{
		"":          "ro",
		"rw":        "ro",
		"ro":        "ro",
		"rw,z":      "z,ro",
		"z":         "z,ro",
		"rw,rslave": "rslave,ro",
	}
	for raw, want := range cases {
		if got := sandboxBindOptions(raw); got != want {
			t.Fatalf("sandboxBindOptions(%q) = %q, want %q", raw, got, want)
		}
	}
}
