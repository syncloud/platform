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

type OsUpgradeReport interface {
	Set(reason string)
}

type OsUpgradeJob struct {
	upgrader  OsUpgrader
	disk      FreeSpace
	gate      OsUpgradeGate
	snapd     SnapdInstallerInfo
	guard     UpdateGuard
	scheduler Scheduler
	provider  date.Provider
	report    OsUpgradeReport
	lastRun   time.Time
	logger    *zap.Logger
}

func NewOsUpgradeJob(upgrader OsUpgrader, disk FreeSpace, gate OsUpgradeGate, snapd SnapdInstallerInfo, guard UpdateGuard, scheduler Scheduler, provider date.Provider, report OsUpgradeReport, logger *zap.Logger) *OsUpgradeJob {
	return &OsUpgradeJob{
		upgrader:  upgrader,
		disk:      disk,
		gate:      gate,
		snapd:     snapd,
		guard:     guard,
		scheduler: scheduler,
		provider:  provider,
		report:    report,
		logger:    logger,
	}
}

func (j *OsUpgradeJob) Run() error {
	err := j.run()
	if err != nil {
		j.report.Set(err.Error())
	}
	return err
}

func (j *OsUpgradeJob) run() error {
	status, err := j.upgrader.Status()
	if err != nil {
		return err
	}
	if status.Upgrading {
		return nil
	}
	if status.Failure != "" && status.Target != "" {
		j.report.Set(status.Failure)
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
		j.report.Set(fmt.Sprintf("%s is not a release this platform can upgrade to", target))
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
	installed := strings.TrimSpace(snapd.InstalledVersion)
	store := strings.TrimSpace(snapd.StoreVersion)
	if store != installed {
		j.logger.Info("not upgrading os until snapd is upgraded", zap.String("installed", installed), zap.String("store", store))
		j.report.Set(fmt.Sprintf("waiting for snapd %s, installed %s", store, installed))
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
		j.report.Set(fmt.Sprintf("waiting for other updates: %v", err))
		return nil
	}
	j.logger.Info("upgrading os", zap.String("from", status.Release.Codename), zap.String("to", target))
	j.report.Set(fmt.Sprintf("upgrading %s to %s", status.Release.Codename, target))
	return j.upgrader.Start(target)
}
