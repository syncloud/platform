package cron

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/syncloud/platform/distro"
	"github.com/syncloud/platform/log"
	"github.com/syncloud/platform/snap/model"
)

func newOsUpgradeJob(status *distro.Status, free uint64) (*OsUpgradeJob, *OsUpgraderStub, *DateProviderStub) {
	return newGatedOsUpgradeJob(status, free, "bookworm")
}

func newGatedOsUpgradeJob(status *distro.Status, free uint64, target string) (*OsUpgradeJob, *OsUpgraderStub, *DateProviderStub) {
	j, upgrader, provider, _ := newGuardedOsUpgradeJob(status, free, target)
	return j, upgrader, provider
}

func newGuardedOsUpgradeJob(status *distro.Status, free uint64, target string) (*OsUpgradeJob, *OsUpgraderStub, *DateProviderStub, *UpdateGuardStub) {
	j, upgrader, provider, guard, _ := newSnapdOsUpgradeJob(status, free, target)
	return j, upgrader, provider, guard
}

func newSnapdOsUpgradeJob(status *distro.Status, free uint64, target string) (*OsUpgradeJob, *OsUpgraderStub, *DateProviderStub, *UpdateGuardStub, *InstallerInfoStub) {
	j, upgrader, provider, guard, snapd, _ := newReportedOsUpgradeJob(status, free, target)
	return j, upgrader, provider, guard, snapd
}

func newReportedOsUpgradeJob(status *distro.Status, free uint64, target string) (*OsUpgradeJob, *OsUpgraderStub, *DateProviderStub, *UpdateGuardStub, *InstallerInfoStub, *OsUpgradeReportStub) {
	upgrader := &OsUpgraderStub{status: status}
	provider := &DateProviderStub{}
	guard := &UpdateGuardStub{}
	snapd := &InstallerInfoStub{info: &model.InstallerInfo{StoreVersion: "671\n", InstalledVersion: "671"}}
	report := &OsUpgradeReportStub{}
	j := NewOsUpgradeJob(upgrader, &FreeSpaceStub{free: free}, &OsUpgradeGateStub{target: target}, snapd, guard, &SimpleScheduler{}, provider, report, log.Default())
	return j, upgrader, provider, guard, snapd, report
}

func TestOsUpgradeJob_WaitsForSnapdUpgradeUntilTheNextNight(t *testing.T) {
	j, upgrader, provider, _, snapd := newSnapdOsUpgradeJob(buster(), OsUpgradeMinFree, "bookworm")
	snapd.info = &model.InstallerInfo{StoreVersion: "671", InstalledVersion: "595"}
	provider.now = atHour(OsUpgradeHour)
	assert.NoError(t, j.Run())
	assert.Equal(t, 0, upgrader.started)
	snapd.info = &model.InstallerInfo{StoreVersion: "671", InstalledVersion: "671"}
	provider.now = provider.now.Add(5 * time.Minute)
	assert.NoError(t, j.Run())
	assert.Equal(t, 0, upgrader.started)
	provider.now = provider.now.Add(24 * time.Hour)
	assert.NoError(t, j.Run())
	assert.Equal(t, 1, upgrader.started)
}

func TestOsUpgradeJob_DoesNotUpgradeWhenSnapdVersionIsUnknown(t *testing.T) {
	j, upgrader, provider, _, snapd := newSnapdOsUpgradeJob(buster(), OsUpgradeMinFree, "bookworm")
	snapd.info = nil
	snapd.err = assert.AnError
	provider.now = atHour(OsUpgradeHour)
	assert.Error(t, j.Run())
	assert.Equal(t, 0, upgrader.started)
}

func TestOsUpgradeJob_DoesNotAskForSnapdWhenNothingToUpgrade(t *testing.T) {
	status := &distro.Status{Release: distro.Release{Codename: "bookworm"}}
	j, _, provider, _, snapd := newSnapdOsUpgradeJob(status, OsUpgradeMinFree, "bookworm")
	snapd.info = nil
	snapd.err = assert.AnError
	provider.now = atHour(OsUpgradeHour)
	assert.NoError(t, j.Run())
}

func TestOsUpgradeJob_WaitsForOtherUpdatesWithinItsHour(t *testing.T) {
	j, upgrader, provider, guard := newGuardedOsUpgradeJob(buster(), OsUpgradeMinFree, "bookworm")
	provider.now = atHour(OsUpgradeHour)
	guard.err = assert.AnError
	assert.NoError(t, j.Run())
	assert.Equal(t, 0, upgrader.started)
	guard.err = nil
	provider.now = provider.now.Add(5 * time.Minute)
	assert.NoError(t, j.Run())
	assert.Equal(t, 1, upgrader.started)
}

func TestOsUpgradeJob_RebootWaitsForOtherUpdates(t *testing.T) {
	status := &distro.Status{Release: distro.Release{Codename: "bookworm"}, RebootPending: true}
	j, upgrader, provider, guard := newGuardedOsUpgradeJob(status, OsUpgradeMinFree, "")
	provider.now = atHour(OsUpgradeHour + 1)
	guard.err = assert.AnError
	assert.NoError(t, j.Run())
	assert.Equal(t, 0, upgrader.rebooted)
	guard.err = nil
	assert.NoError(t, j.Run())
	assert.Equal(t, 1, upgrader.rebooted)
}

func buster() *distro.Status {
	return &distro.Status{Release: distro.Release{Codename: "buster"}, Target: "bookworm"}
}

func TestOsUpgradeJob_UpgradesBusterAtNight(t *testing.T) {
	j, upgrader, provider := newOsUpgradeJob(buster(), OsUpgradeMinFree)
	provider.now = atHour(OsUpgradeHour)
	assert.NoError(t, j.Run())
	assert.Equal(t, 1, upgrader.started)
	assert.Equal(t, "bookworm", upgrader.target)
}

func TestOsUpgradeJob_StopsAtTheReleaseRedirectAllows(t *testing.T) {
	j, upgrader, provider := newGatedOsUpgradeJob(buster(), OsUpgradeMinFree, "bullseye")
	provider.now = atHour(OsUpgradeHour)
	assert.NoError(t, j.Run())
	assert.Equal(t, 1, upgrader.started)
	assert.Equal(t, "bullseye", upgrader.target)
}

func TestOsUpgradeJob_IgnoresATargetItDoesNotKnow(t *testing.T) {
	for _, target := range []string{"trixie", "bookwrom"} {
		j, upgrader, provider := newGatedOsUpgradeJob(buster(), OsUpgradeMinFree, target)
		provider.now = atHour(OsUpgradeHour)
		assert.NoError(t, j.Run())
		assert.Equal(t, 0, upgrader.started, target)
	}
}

func TestOsUpgradeJob_LeavesReleaseRedirectAllows(t *testing.T) {
	status := &distro.Status{Release: distro.Release{Codename: "bullseye"}, Target: "bookworm"}
	j, upgrader, provider := newGatedOsUpgradeJob(status, OsUpgradeMinFree, "bullseye")
	provider.now = atHour(OsUpgradeHour)
	assert.NoError(t, j.Run())
	assert.Equal(t, 0, upgrader.started)
}

func TestOsUpgradeJob_WaitsForRedirectToAllowIt(t *testing.T) {
	j, upgrader, provider := newGatedOsUpgradeJob(buster(), OsUpgradeMinFree, "")
	provider.now = atHour(OsUpgradeHour)
	assert.NoError(t, j.Run())
	assert.Equal(t, 0, upgrader.started)
}

func TestOsUpgradeJob_FinishesWithoutRedirect(t *testing.T) {
	status := buster()
	status.RebootPending = true
	j, upgrader, provider := newGatedOsUpgradeJob(status, OsUpgradeMinFree, "")
	provider.now = atHour(OsUpgradeHour + 5)
	assert.NoError(t, j.Run())
	assert.Equal(t, 1, upgrader.rebooted)
}

func TestOsUpgradeJob_WaitsForItsHour(t *testing.T) {
	j, upgrader, provider := newOsUpgradeJob(buster(), OsUpgradeMinFree)
	provider.now = atHour(OsUpgradeHour + 1)
	assert.NoError(t, j.Run())
	assert.Equal(t, 0, upgrader.started)
}

func TestOsUpgradeJob_OncePerHour(t *testing.T) {
	j, upgrader, provider := newOsUpgradeJob(buster(), OsUpgradeMinFree)
	provider.now = atHour(OsUpgradeHour)
	assert.NoError(t, j.Run())
	assert.NoError(t, j.Run())
	assert.Equal(t, 1, upgrader.started)
}

func TestOsUpgradeJob_LeavesBookwormAlone(t *testing.T) {
	j, upgrader, provider := newOsUpgradeJob(&distro.Status{Release: distro.Release{Codename: "bookworm"}}, OsUpgradeMinFree)
	provider.now = atHour(OsUpgradeHour)
	assert.NoError(t, j.Run())
	assert.Equal(t, 0, upgrader.started)
	assert.Equal(t, 0, upgrader.rebooted)
}

func TestOsUpgradeJob_DoesNotStartTwice(t *testing.T) {
	status := buster()
	status.Upgrading = true
	j, upgrader, provider := newOsUpgradeJob(status, OsUpgradeMinFree)
	provider.now = atHour(OsUpgradeHour)
	assert.NoError(t, j.Run())
	assert.Equal(t, 0, upgrader.started)
}

func TestOsUpgradeJob_RefusesWithoutSpace(t *testing.T) {
	j, upgrader, provider := newOsUpgradeJob(buster(), OsUpgradeMinFree-1)
	provider.now = atHour(OsUpgradeHour)
	assert.Error(t, j.Run())
	assert.Equal(t, 0, upgrader.started)
}

func TestOsUpgradeJob_RebootsAsSoonAsTheUpgradeFinishes(t *testing.T) {
	j, upgrader, provider := newOsUpgradeJob(&distro.Status{Release: distro.Release{Codename: "bookworm"}, RebootPending: true}, OsUpgradeMinFree)
	provider.now = atHour(OsUpgradeHour + 1)
	assert.NoError(t, j.Run())
	assert.Equal(t, 1, upgrader.rebooted)
	assert.Equal(t, 0, upgrader.started)
}

func TestOsUpgradeJob_DoesNotRebootWhileUpgrading(t *testing.T) {
	status := &distro.Status{Release: distro.Release{Codename: "bullseye"}, Target: "bookworm", Upgrading: true, RebootPending: true}
	j, upgrader, provider := newOsUpgradeJob(status, OsUpgradeMinFree)
	provider.now = atHour(OsUpgradeHour)
	assert.NoError(t, j.Run())
	assert.Equal(t, 0, upgrader.rebooted)
	assert.Equal(t, 0, upgrader.started)
}

func TestOsUpgradeJob_ReportsWaitingForSnapd(t *testing.T) {
	j, _, provider, _, snapd, report := newReportedOsUpgradeJob(buster(), OsUpgradeMinFree, "bookworm")
	snapd.info = &model.InstallerInfo{StoreVersion: "678\n", InstalledVersion: "671"}
	provider.now = atHour(OsUpgradeHour)
	assert.NoError(t, j.Run())
	assert.Equal(t, "waiting for snapd 678, installed 671", report.reason)
}

func TestOsUpgradeJob_ReportsLowDisk(t *testing.T) {
	j, _, provider, _, _, report := newReportedOsUpgradeJob(buster(), OsUpgradeMinFree-1, "bookworm")
	provider.now = atHour(OsUpgradeHour)
	assert.Error(t, j.Run())
	assert.Equal(t, "not upgrading buster to bookworm: 3221225471 bytes free on /, need 3221225472", report.reason)
}

func TestOsUpgradeJob_ReportsBusy(t *testing.T) {
	j, _, provider, guard, _, report := newReportedOsUpgradeJob(buster(), OsUpgradeMinFree, "bookworm")
	guard.err = assert.AnError
	provider.now = atHour(OsUpgradeHour)
	assert.NoError(t, j.Run())
	assert.Equal(t, "waiting for other updates: "+assert.AnError.Error(), report.reason)
}

func TestOsUpgradeJob_ReportsUnknownTarget(t *testing.T) {
	j, _, provider, _, _, report := newReportedOsUpgradeJob(buster(), OsUpgradeMinFree, "sid")
	provider.now = atHour(OsUpgradeHour)
	assert.NoError(t, j.Run())
	assert.Equal(t, "sid is not a release this platform can upgrade to", report.reason)
}

func TestOsUpgradeJob_ReportsUpgrading(t *testing.T) {
	j, _, provider, _, _, report := newReportedOsUpgradeJob(buster(), OsUpgradeMinFree, "bookworm")
	provider.now = atHour(OsUpgradeHour)
	assert.NoError(t, j.Run())
	assert.Equal(t, "upgrading buster to bookworm", report.reason)
}

func TestOsUpgradeJob_ReportsNothingWhenNotTargeted(t *testing.T) {
	j, _, provider, _, _, report := newReportedOsUpgradeJob(buster(), OsUpgradeMinFree, "")
	provider.now = atHour(OsUpgradeHour)
	assert.NoError(t, j.Run())
	assert.Equal(t, "", report.reason)
}

func TestOsUpgradeJob_ReportsFailure(t *testing.T) {
	status := buster()
	status.Failure = "os upgrade failed: unable to download bullseye"
	j, _, provider, _, _, report := newReportedOsUpgradeJob(status, OsUpgradeMinFree, "bookworm")
	provider.now = atHour(OsUpgradeHour + 1)
	assert.NoError(t, j.Run())
	assert.Equal(t, "os upgrade failed: unable to download bullseye", report.reason)
}

func TestOsUpgradeJob_ReportsRetryAfterFailure(t *testing.T) {
	status := buster()
	status.Failure = "os upgrade did not finish"
	j, upgrader, provider, _, _, report := newReportedOsUpgradeJob(status, OsUpgradeMinFree, "bookworm")
	provider.now = atHour(OsUpgradeHour)
	assert.NoError(t, j.Run())
	assert.Equal(t, 1, upgrader.started)
	assert.Equal(t, "upgrading buster to bookworm", report.reason)
}

func TestOsUpgradeJob_ReportsNoFailureOnceUpgraded(t *testing.T) {
	status := &distro.Status{Release: distro.Release{Codename: "bookworm"}, Failure: "os upgrade did not finish"}
	j, _, provider, _, _, report := newReportedOsUpgradeJob(status, OsUpgradeMinFree, "bookworm")
	provider.now = atHour(OsUpgradeHour)
	assert.NoError(t, j.Run())
	assert.Equal(t, "", report.reason)
}
