package distro

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/syncloud/platform/log"
)

func newUpgrader(t *testing.T, codename string, state string) (*Upgrader, *ExecutorStub, string) {
	dir := t.TempDir()
	binary := filepath.Join(dir, "os-upgrade")
	assert.NoError(t, os.WriteFile(binary, []byte("binary"), 0755))
	executor := &ExecutorStub{output: map[string]string{"systemctl": state + "\n"}}
	workDir := filepath.Join(dir, "work")
	return NewUpgrader(&ReleaseSourceStub{codename: codename}, executor, binary, workDir, log.Default()), executor, workDir
}

func TestUpgrader_Status_BusterTargetsBookworm(t *testing.T) {
	upgrader, _, _ := newUpgrader(t, "buster", "inactive")
	status, err := upgrader.Status()
	assert.NoError(t, err)
	assert.Equal(t, "buster", status.Release.Codename)
	assert.Equal(t, "bookworm", status.Target)
	assert.Equal(t, "Debian GNU/Linux 12 (bookworm)", status.TargetName)
	assert.False(t, status.Upgrading)
	assert.False(t, status.RebootPending)
}

func TestUpgrader_Status_BookwormHasNoTarget(t *testing.T) {
	upgrader, _, _ := newUpgrader(t, "bookworm", "inactive")
	status, err := upgrader.Status()
	assert.NoError(t, err)
	assert.Equal(t, "", status.Target)
}

func TestUpgrader_Status_Upgrading(t *testing.T) {
	upgrader, _, _ := newUpgrader(t, "buster", "active")
	status, err := upgrader.Status()
	assert.NoError(t, err)
	assert.True(t, status.Upgrading)
}

func TestUpgrader_Start_RunsCopyInTransientUnit(t *testing.T) {
	upgrader, executor, workDir := newUpgrader(t, "buster", "inactive")
	assert.NoError(t, upgrader.Start("bookworm"))
	copied := filepath.Join(workDir, "os-upgrade")
	info, err := os.Stat(copied)
	assert.NoError(t, err)
	assert.Equal(t, os.FileMode(0700), info.Mode().Perm())
	assert.Equal(t, "systemd-run --unit=platform-os-upgrade --collect --description=Debian release upgrade to bookworm "+copied+" "+filepath.Join(workDir, "reboot-pending")+" "+filepath.Join(workDir, "outcome")+" bookworm", executor.calls[1])
}

func TestUpgrader_Start_RefusesUnknownTarget(t *testing.T) {
	upgrader, executor, _ := newUpgrader(t, "buster", "inactive")
	assert.Error(t, upgrader.Start("trixie"))
	assert.Len(t, executor.calls, 0)
}

func TestUpgrader_Start_RefusesWhileRunning(t *testing.T) {
	upgrader, executor, _ := newUpgrader(t, "buster", "activating")
	assert.ErrorIs(t, upgrader.Start("bookworm"), ErrUpgradeRunning)
	assert.Len(t, executor.calls, 1)
}

func TestUpgrader_Reboot_ClearsMarker(t *testing.T) {
	upgrader, executor, workDir := newUpgrader(t, "bookworm", "inactive")
	assert.NoError(t, os.MkdirAll(workDir, 0700))
	assert.NoError(t, os.WriteFile(filepath.Join(workDir, "reboot-pending"), nil, 0600))
	pending, err := upgrader.RebootPending()
	assert.NoError(t, err)
	assert.True(t, pending)
	assert.NoError(t, upgrader.Reboot())
	pending, err = upgrader.RebootPending()
	assert.NoError(t, err)
	assert.False(t, pending)
	assert.Equal(t, "systemctl reboot", executor.calls[0])
}

func TestUpgrader_Status_Failure(t *testing.T) {
	upgrader, _, workDir := newUpgrader(t, "buster", "inactive")
	assert.NoError(t, os.MkdirAll(workDir, 0700))
	assert.NoError(t, os.WriteFile(filepath.Join(workDir, "outcome"), []byte("os upgrade failed: unable to download bullseye\n"), 0600))
	status, err := upgrader.Status()
	assert.NoError(t, err)
	assert.Equal(t, "os upgrade failed: unable to download bullseye", status.Failure)
}

func TestUpgrader_Status_NoFailureWhileUpgrading(t *testing.T) {
	upgrader, _, workDir := newUpgrader(t, "buster", "active")
	assert.NoError(t, os.MkdirAll(workDir, 0700))
	assert.NoError(t, os.WriteFile(filepath.Join(workDir, "outcome"), []byte("os upgrade did not finish"), 0600))
	status, err := upgrader.Status()
	assert.NoError(t, err)
	assert.Equal(t, "", status.Failure)
}

func TestUpgrader_Status_NoFailureWithoutOutcome(t *testing.T) {
	upgrader, _, _ := newUpgrader(t, "buster", "inactive")
	status, err := upgrader.Status()
	assert.NoError(t, err)
	assert.Equal(t, "", status.Failure)
}
