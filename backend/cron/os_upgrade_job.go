package cron

import (
	"fmt"
	"strings"
	"time"

	"github.com/syncloud/platform/date"
	"github.com/syncloud/platform/distro"
	"go.uber.org/zap"
)

const (
	OsUpgradeEveryDay = 0
	OsUpgradeHour     = 3
	OsUpgradeMinFree  = uint64(3) << 30
)

type OsUpgrader interface {
	Status() (*distro.Status, error)
	Start(target string) error
	Reboot() error
}

type FreeSpace interface {
	Free(path string) (uint64, error)
}

type OsUpgradeGate interface {
	OsUpgradeTarget() string
}

type OsUpgradeJob struct {
	upgrader  OsUpgrader
	disk      FreeSpace
	gate      OsUpgradeGate
	snapd     SnapdInstallerInfo
	guard     UpdateGuard
	scheduler Scheduler
	provider  date.Provider
	lastRun   time.Time
	logger    *zap.Logger
}

func NewOsUpgradeJob(upgrader OsUpgrader, disk FreeSpace, gate OsUpgradeGate, snapd SnapdInstallerInfo, guard UpdateGuard, scheduler Scheduler, provider date.Provider, logger *zap.Logger) *OsUpgradeJob {
	return &OsUpgradeJob{
		upgrader:  upgrader,
		disk:      disk,
		gate:      gate,
		snapd:     snapd,
		guard:     guard,
		scheduler: scheduler,
		provider:  provider,
		logger:    logger,
	}
}

func (j *OsUpgradeJob) Run() error {
	status, err := j.upgrader.Status()
	if err != nil {
		return err
	}
	if status.Upgrading {
		return nil
	}
	if status.RebootPending {
		err = j.guard.Idle()
		if err != nil {
			j.logger.Info("not rebooting after os upgrade yet", zap.Error(err))
			return nil
		}
		return j.upgrader.Reboot()
	}
	now := j.provider.Now()
	if !j.scheduler.ShouldRun(OsUpgradeEveryDay, OsUpgradeHour, now, j.lastRun) {
		return nil
	}
	previousRun := j.lastRun
	j.lastRun = now
	if status.Target == "" {
		return nil
	}
	target := j.gate.OsUpgradeTarget()
	if target == "" {
		j.logger.Info("os upgrade is not enabled for this device yet", zap.String("from", status.Release.Codename), zap.String("to", status.Target))
		return nil
	}
	if !distro.SupportedPath.Known(target) {
		j.logger.Info("os upgrade target is not a release this platform can upgrade to", zap.String("os", status.Release.Codename), zap.String("target", target))
		return nil
	}
	if !distro.SupportedPath.Before(status.Release.Codename, target) {
		j.logger.Info("os is already at the release redirect allows", zap.String("os", status.Release.Codename), zap.String("allowed", target))
		return nil
	}
	snapd, err := j.snapd.Installer()
	if err != nil {
		return err
	}
	if strings.TrimSpace(snapd.StoreVersion) != strings.TrimSpace(snapd.InstalledVersion) {
		j.logger.Info("not upgrading os until snapd is upgraded",
			zap.String("installed", strings.TrimSpace(snapd.InstalledVersion)),
			zap.String("store", strings.TrimSpace(snapd.StoreVersion)))
		return nil
	}
	free, err := j.disk.Free("/")
	if err != nil {
		return err
	}
	if free < OsUpgradeMinFree {
		return fmt.Errorf("not upgrading %s to %s: %d bytes free on /, need %d", status.Release.Codename, target, free, OsUpgradeMinFree)
	}
	err = j.guard.Idle()
	if err != nil {
		j.lastRun = previousRun
		j.logger.Info("not upgrading os yet", zap.Error(err))
		return nil
	}
	j.logger.Info("upgrading os", zap.String("from", status.Release.Codename), zap.String("to", target))
	return j.upgrader.Start(target)
}
