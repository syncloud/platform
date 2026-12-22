package update

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/syncloud/platform/distro"
	"github.com/syncloud/platform/snap/model"
	"go.uber.org/zap"
)

const (
	PlanFile      = "/var/snap/platform/current/system-upgrade.json"
	StepPlatform  = "platform"
	StepInstaller = "installer"
	StepOs        = "os"
	PlatformApp   = "platform"
	ContinueDelay = 10 * time.Second
)

var ErrNothingToUpgrade = errors.New("everything is up to date")

type Store interface {
	Find(name string) (*model.SyncloudAppVersions, error)
	Upgrade(name string) error
	Installer() (*model.InstallerInfo, error)
}

type SnapdUpgrader interface {
	Upgrade(version string) error
}

type OsUpgrader interface {
	Status() (*distro.Status, error)
	Start(target string) error
}

type OsUpgradeGate interface {
	OsUpgradeTarget() string
}

type IdleGuard interface {
	Idle() error
}

type System struct {
	store    Store
	snapd    SnapdUpgrader
	os       OsUpgrader
	gate     OsUpgradeGate
	guard    IdleGuard
	planFile string
	mutex    sync.Mutex
	logger   *zap.Logger
}

func NewSystem(store Store, snapd SnapdUpgrader, osUpgrader OsUpgrader, gate OsUpgradeGate, guard IdleGuard, planFile string, logger *zap.Logger) *System {
	return &System{
		store:    store,
		snapd:    snapd,
		os:       osUpgrader,
		gate:     gate,
		guard:    guard,
		planFile: planFile,
		logger:   logger,
	}
}

func (s *System) Request() error {
	if !s.mutex.TryLock() {
		return ErrBusy
	}
	defer s.mutex.Unlock()
	plan, err := s.load()
	if err != nil {
		return err
	}
	if plan != nil && plan.Error == "" {
		return ErrBusy
	}
	err = s.guard.Idle()
	if err != nil {
		return err
	}
	steps, err := s.available()
	if err != nil {
		return err
	}
	if len(steps) == 0 {
		return ErrNothingToUpgrade
	}
	s.logger.Info("system upgrade requested", zap.Strings("steps", steps))
	return s.save(&Plan{Steps: steps})
}

func (s *System) Progress() (*Progress, error) {
	plan, err := s.load()
	if err != nil {
		return nil, err
	}
	if plan == nil {
		return &Progress{}, nil
	}
	if plan.Error != "" {
		return &Progress{Error: plan.Error}, nil
	}
	step := plan.Current
	if step == "" && len(plan.Steps) > 0 {
		step = plan.Steps[0]
	}
	return &Progress{Running: true, Step: step}, nil
}

func (s *System) Continue() error {
	s.mutex.Lock()
	defer s.mutex.Unlock()
	plan, err := s.load()
	if err != nil {
		return err
	}
	if plan == nil || plan.Error != "" {
		return nil
	}
	err = s.guard.Idle()
	if errors.Is(err, ErrBusy) {
		return nil
	}
	if err != nil {
		return err
	}
	if len(plan.Steps) == 0 {
		s.logger.Info("system upgrade finished")
		return os.Remove(s.planFile)
	}
	step := plan.Steps[0]
	plan.Current = step
	plan.Steps = plan.Steps[1:]
	err = s.save(plan)
	if err != nil {
		return err
	}
	s.logger.Info("system upgrade step", zap.String("step", step))
	err = s.run(step)
	if err != nil {
		s.logger.Error("system upgrade step failed", zap.String("step", step), zap.Error(err))
		return errors.Join(err, s.save(&Plan{Error: fmt.Sprintf("%s: %v", step, err)}))
	}
	return nil
}

func (s *System) Start() error {
	go func() {
		for {
			err := s.Continue()
			if err != nil {
				s.logger.Error("system upgrade", zap.Error(err))
			}
			time.Sleep(ContinueDelay)
		}
	}()
	return nil
}

func (s *System) run(step string) error {
	switch step {
	case StepPlatform:
		available, err := s.platformAvailable()
		if err != nil || !available {
			return err
		}
		return s.store.Upgrade(PlatformApp)
	case StepInstaller:
		info, err := s.store.Installer()
		if err != nil {
			return err
		}
		if !installerAvailable(info) {
			return nil
		}
		return s.snapd.Upgrade(strings.TrimSpace(info.StoreVersion))
	case StepOs:
		info, err := s.store.Installer()
		if err != nil {
			return err
		}
		if installerAvailable(info) {
			return fmt.Errorf("installer %s is older than %s, upgrade it first", strings.TrimSpace(info.InstalledVersion), strings.TrimSpace(info.StoreVersion))
		}
		status, err := s.os.Status()
		if err != nil {
			return err
		}
		target := s.OsTarget(status)
		if target == "" {
			return nil
		}
		return s.os.Start(target)
	}
	return fmt.Errorf("unknown step %s", step)
}

func (s *System) available() ([]string, error) {
	var steps []string
	platform, err := s.platformAvailable()
	if err != nil {
		return nil, err
	}
	if platform {
		steps = append(steps, StepPlatform)
	}
	info, err := s.store.Installer()
	if err != nil {
		return nil, err
	}
	if installerAvailable(info) {
		steps = append(steps, StepInstaller)
	}
	status, err := s.os.Status()
	if err != nil {
		return nil, err
	}
	if s.OsTarget(status) != "" {
		steps = append(steps, StepOs)
	}
	return steps, nil
}

func (s *System) OsTarget(status *distro.Status) string {
	target := s.gate.OsUpgradeTarget()
	if !distro.SupportedPath.Known(target) {
		return ""
	}
	if !distro.SupportedPath.Before(status.Release.Codename, target) {
		return ""
	}
	return target
}

func (s *System) platformAvailable() (bool, error) {
	app, err := s.store.Find(PlatformApp)
	if err != nil {
		return false, err
	}
	if app.InstalledVersion == nil || app.CurrentVersion == nil {
		return false, nil
	}
	return *app.InstalledVersion != *app.CurrentVersion, nil
}

func installerAvailable(info *model.InstallerInfo) bool {
	return strings.TrimSpace(info.StoreVersion) != strings.TrimSpace(info.InstalledVersion)
}

func (s *System) load() (*Plan, error) {
	content, err := os.ReadFile(s.planFile)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var plan Plan
	err = json.Unmarshal(content, &plan)
	if err != nil {
		return nil, err
	}
	return &plan, nil
}

func (s *System) save(plan *Plan) error {
	content, err := json.Marshal(plan)
	if err != nil {
		return err
	}
	tmp := s.planFile + ".tmp"
	err = os.WriteFile(tmp, content, 0600)
	if err != nil {
		return err
	}
	return os.Rename(tmp, s.planFile)
}
