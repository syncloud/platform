package update

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/syncloud/platform/log"
	"github.com/syncloud/platform/snap/model"
)

type fixture struct {
	system *System
	store  *StoreStub
	snapd  *SnapdUpgraderStub
	os     *OsUpgraderStub
	gate   *OsUpgradeGateStub
	guard  *IdleGuardStub
	plan   string
}

func newFixture(t *testing.T) *fixture {
	f := &fixture{
		store: &StoreStub{installed: "100", current: "101", installer: model.InstallerInfo{InstalledVersion: "50", StoreVersion: "51\n"}},
		snapd: &SnapdUpgraderStub{},
		os:    &OsUpgraderStub{target: "bookworm"},
		gate:  &OsUpgradeGateStub{target: "bookworm"},
		guard: &IdleGuardStub{},
		plan:  filepath.Join(t.TempDir(), "system-upgrade.json"),
	}
	f.system = NewSystem(f.store, f.snapd, f.os, f.gate, f.guard, f.plan, log.Default())
	return f
}

func (f *fixture) progress(t *testing.T) *Progress {
	progress, err := f.system.Progress()
	assert.NoError(t, err)
	return progress
}

func TestSystem_RunsEveryStepInOrder(t *testing.T) {
	f := newFixture(t)
	assert.NoError(t, f.system.Request())
	assert.Equal(t, &Progress{Running: true, Step: StepPlatform}, f.progress(t))

	assert.NoError(t, f.system.Continue())
	assert.Equal(t, []string{"platform"}, f.store.upgraded)
	assert.Equal(t, StepPlatform, f.progress(t).Step)

	f.store.installed = "101"
	assert.NoError(t, f.system.Continue())
	assert.Equal(t, []string{"51"}, f.snapd.versions)
	assert.Equal(t, StepInstaller, f.progress(t).Step)

	f.store.installer.InstalledVersion = "51"
	assert.NoError(t, f.system.Continue())
	assert.Equal(t, []string{"bookworm"}, f.os.started)
	assert.Equal(t, StepOs, f.progress(t).Step)

	assert.NoError(t, f.system.Continue())
	assert.Equal(t, &Progress{}, f.progress(t))
	_, err := os.Stat(f.plan)
	assert.True(t, os.IsNotExist(err))
}

func TestSystem_WaitsWhileAnotherUpdateRuns(t *testing.T) {
	f := newFixture(t)
	assert.NoError(t, f.system.Request())
	assert.NoError(t, f.system.Continue())
	f.guard.err = fmt.Errorf("%w: snap change", ErrBusy)
	assert.NoError(t, f.system.Continue())
	assert.NoError(t, f.system.Continue())
	assert.Len(t, f.snapd.versions, 0)
	assert.True(t, f.progress(t).Running)
	f.guard.err = nil
	assert.NoError(t, f.system.Continue())
	assert.Len(t, f.snapd.versions, 1)
}

func TestSystem_SkipsAStepThatIsNoLongerNeeded(t *testing.T) {
	f := newFixture(t)
	assert.NoError(t, f.system.Request())
	f.store.installed = "101"
	assert.NoError(t, f.system.Continue())
	assert.Len(t, f.store.upgraded, 0)
}

func TestSystem_OnlyWhatIsAvailable(t *testing.T) {
	f := newFixture(t)
	f.store.installed = "101"
	f.store.installer.StoreVersion = "50"
	assert.NoError(t, f.system.Request())
	assert.Equal(t, StepOs, f.progress(t).Step)
	assert.NoError(t, f.system.Continue())
	assert.Len(t, f.store.upgraded, 0)
	assert.Len(t, f.snapd.versions, 0)
	assert.Equal(t, []string{"bookworm"}, f.os.started)
}

func TestSystem_NothingToUpgrade(t *testing.T) {
	f := newFixture(t)
	f.store.installed = "101"
	f.store.installer.StoreVersion = "50"
	f.os.target = ""
	assert.ErrorIs(t, f.system.Request(), ErrNothingToUpgrade)
	assert.Equal(t, &Progress{}, f.progress(t))
}

func TestSystem_RefusesWhileAnotherUpdateRuns(t *testing.T) {
	f := newFixture(t)
	f.guard.err = fmt.Errorf("%w: os upgrade", ErrBusy)
	assert.ErrorIs(t, f.system.Request(), ErrBusy)
	assert.Equal(t, &Progress{}, f.progress(t))
}

func TestSystem_RefusesASecondRequest(t *testing.T) {
	f := newFixture(t)
	assert.NoError(t, f.system.Request())
	assert.ErrorIs(t, f.system.Request(), ErrBusy)
}

func TestSystem_StopsOnFailure(t *testing.T) {
	f := newFixture(t)
	f.store.upgradeErr = fmt.Errorf("store is down")
	assert.NoError(t, f.system.Request())
	assert.Error(t, f.system.Continue())
	assert.Equal(t, &Progress{Error: "platform: store is down"}, f.progress(t))
	assert.NoError(t, f.system.Continue())
	assert.Len(t, f.snapd.versions, 0)
	assert.Len(t, f.os.started, 0)

	f.store.upgradeErr = nil
	assert.NoError(t, f.system.Request())
	assert.True(t, f.progress(t).Running)
}

func TestSystem_LeavesTheOsAloneUntilRedirectAllowsIt(t *testing.T) {
	for _, target := range []string{"", "bookwrom", "trixie", "buster"} {
		f := newFixture(t)
		f.gate.target = target
		assert.NoError(t, f.system.Request(), target)
		for f.progress(t).Running {
			f.store.installed = "101"
			assert.NoError(t, f.system.Continue())
		}
		assert.Len(t, f.os.started, 0, target)
		assert.Len(t, f.snapd.versions, 1, target)
	}
}

func TestSystem_OsOnlyWhenRedirectAllowsIt(t *testing.T) {
	f := newFixture(t)
	f.store.installed = "101"
	f.store.installer.StoreVersion = "50"
	f.gate.target = ""
	assert.ErrorIs(t, f.system.Request(), ErrNothingToUpgrade)
}

func TestSystem_UpgradesTheOsToTheTargetRedirectAllows(t *testing.T) {
	f := newFixture(t)
	f.store.installed = "101"
	f.store.installer.StoreVersion = "50"
	f.gate.target = "bullseye"
	assert.NoError(t, f.system.Request())
	assert.NoError(t, f.system.Continue())
	assert.Equal(t, []string{"bullseye"}, f.os.started)
}

func TestSystem_DoesNotUpgradeTheOsAfterAnInterruptedInstallerStep(t *testing.T) {
	f := newFixture(t)
	f.store.installed = "101"
	assert.NoError(t, f.system.save(&Plan{Current: StepInstaller, Steps: []string{StepOs}}))

	assert.Error(t, f.system.Continue())

	assert.Len(t, f.os.started, 0)
	assert.Equal(t, &Progress{Error: "os: installer 50 is older than 51, upgrade it first"}, f.progress(t))
	assert.NoError(t, f.system.Request())
	assert.Equal(t, StepInstaller, f.progress(t).Step)
}
