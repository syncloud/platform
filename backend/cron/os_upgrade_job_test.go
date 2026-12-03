package cron

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/syncloud/platform/distro"
	"github.com/syncloud/platform/log"
)

func newOsUpgradeJob(status *distro.Status, free uint64) (*OsUpgradeJob, *OsUpgraderStub, *DateProviderStub) {
	return newGatedOsUpgradeJob(status, free, "bookworm")
}

func newGatedOsUpgradeJob(status *distro.Status, free uint64, target string) (*OsUpgradeJob, *OsUpgraderStub, *DateProviderStub) {
	j, upgrader, provider, _ := newGuardedOsUpgradeJob(status, free, target)
	return j, upgrader, provider
}

func newGuardedOsUpgradeJob(status *distro.Status, free uint64, target string) (*OsUpgradeJob, *OsUpgraderStub, *DateProviderStub, *UpdateGuardStub) {
	upgrader := &OsUpgraderStub{status: status}
	provider := &DateProviderStub{}
	guard := &UpdateGuardStub{}
	j := NewOsUpgradeJob(upgrader, &FreeSpaceStub{free: free}, &OsUpgradeGateStub{target: target}, guard, &SimpleScheduler{}, provider, log.Default())
	return j, upgrader, provider, guard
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
