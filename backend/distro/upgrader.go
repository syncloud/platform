package distro

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"go.uber.org/zap"
)

const (
	UpgradeUnit       = "platform-os-upgrade"
	UpgradeBinary     = "/snap/platform/current/bin/os-upgrade"
	UpgradeWorkDir    = "/var/snap/platform/current/os-upgrade"
	UpgradeTarget     = "bookworm"
	UpgradeTargetName = "Debian GNU/Linux 12 (bookworm)"
)

var ErrUpgradeRunning = errors.New("os upgrade is already running")

type ReleaseSource interface {
	Read() (*Release, error)
}

type Executor interface {
	CombinedOutput(name string, arg ...string) ([]byte, error)
}

type Upgrader struct {
	release  ReleaseSource
	executor Executor
	binary   string
	workDir  string
	logger   *zap.Logger
}

func NewUpgrader(release ReleaseSource, executor Executor, binary string, workDir string, logger *zap.Logger) *Upgrader {
	return &Upgrader{
		release:  release,
		executor: executor,
		binary:   binary,
		workDir:  workDir,
		logger:   logger,
	}
}

func Upgradable(codename string) bool {
	return SupportedPath.Before(codename, UpgradeTarget)
}

func (u *Upgrader) Status() (*Status, error) {
	release, err := u.release.Read()
	if err != nil {
		return nil, err
	}
	running, err := u.Running()
	if err != nil {
		return nil, err
	}
	pending, err := u.RebootPending()
	if err != nil {
		return nil, err
	}
	status := &Status{Release: *release, Upgrading: running, RebootPending: pending}
	if !running {
		status.Failure, err = u.failure()
		if err != nil {
			return nil, err
		}
	}
	if Upgradable(release.Codename) {
		status.Target = UpgradeTarget
		status.TargetName = UpgradeTargetName
	}
	return status, nil
}

func (u *Upgrader) Running() (bool, error) {
	output, err := u.executor.CombinedOutput("systemctl", "show", "--property=ActiveState", "--value", UpgradeUnit)
	if err != nil {
		return false, err
	}
	state := strings.TrimSpace(string(output))
	return state == "active" || state == "activating" || state == "deactivating", nil
}

func (u *Upgrader) Start(target string) error {
	if !SupportedPath.Known(target) {
		return fmt.Errorf("no upgrade path to %s", target)
	}
	running, err := u.Running()
	if err != nil {
		return err
	}
	if running {
		return ErrUpgradeRunning
	}
	content, err := os.ReadFile(u.binary)
	if err != nil {
		return err
	}
	err = os.MkdirAll(u.workDir, 0700)
	if err != nil {
		return err
	}
	binary := filepath.Join(u.workDir, filepath.Base(u.binary))
	err = os.WriteFile(binary, content, 0700)
	if err != nil {
		return err
	}
	u.logger.Info("starting os upgrade", zap.String("unit", UpgradeUnit), zap.String("target", target))
	_, err = u.executor.CombinedOutput("systemd-run",
		"--unit="+UpgradeUnit,
		"--collect",
		"--description=Debian release upgrade to "+target,
		binary, u.rebootMarker(), u.outcomeFile(), target)
	return err
}

func (u *Upgrader) RebootPending() (bool, error) {
	_, err := os.Stat(u.rebootMarker())
	if err == nil {
		return true, nil
	}
	if os.IsNotExist(err) {
		return false, nil
	}
	return false, err
}

func (u *Upgrader) Reboot() error {
	err := os.Remove(u.rebootMarker())
	if err != nil {
		return err
	}
	u.logger.Info("rebooting after os upgrade")
	_, err = u.executor.CombinedOutput("systemctl", "reboot")
	return err
}

func (u *Upgrader) failure() (string, error) {
	content, err := os.ReadFile(u.outcomeFile())
	if errors.Is(err, os.ErrNotExist) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(string(content)), nil
}

func (u *Upgrader) outcomeFile() string {
	return filepath.Join(u.workDir, "outcome")
}

func (u *Upgrader) rebootMarker() string {
	return filepath.Join(u.workDir, "reboot-pending")
}
