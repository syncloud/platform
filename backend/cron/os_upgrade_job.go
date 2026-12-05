package cron

import (
	"fmt"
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
	scheduler Scheduler
	provider  date.Provider
	lastRun   time.Time
	logger    *zap.Logger
}

func NewOsUpgradeJob(upgrader OsUpgrader, disk FreeSpace, gate OsUpgradeGate, scheduler Scheduler, provider date.Provider, logger *zap.Logger) *OsUpgradeJob {
	return &OsUpgradeJob{
		upgrader:  upgrader,
		disk:      disk,
		gate:      gate,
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
		return j.upgrader.Reboot()
	}
	now := j.provider.Now()
	if !j.scheduler.ShouldRun(OsUpgradeEveryDay, OsUpgradeHour, now, j.lastRun) {
		return nil
	}
	j.lastRun = now
	if status.Target == "" {
		return nil
	}
	target := distro.SupportedPath.Limit(j.gate.OsUpgradeTarget())
	if target == "" {
		j.logger.Info("os upgrade is not enabled for this device yet", zap.String("from", status.Release.Codename), zap.String("to", status.Target))
		return nil
	}
	if !distro.SupportedPath.Before(status.Release.Codename, target) {
		j.logger.Info("os is already at the release redirect allows", zap.String("os", status.Release.Codename), zap.String("allowed", target))
		return nil
	}
	free, err := j.disk.Free("/")
	if err != nil {
		return err
	}
	if free < OsUpgradeMinFree {
		return fmt.Errorf("not upgrading %s to %s: %d bytes free on /, need %d", status.Release.Codename, target, free, OsUpgradeMinFree)
	}
	j.logger.Info("upgrading os", zap.String("from", status.Release.Codename), zap.String("to", target))
	return j.upgrader.Start(target)
}
