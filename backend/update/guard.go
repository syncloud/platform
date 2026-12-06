package update

import (
	"errors"
	"fmt"
	"strings"

	"github.com/syncloud/platform/distro"
	"github.com/syncloud/platform/snap"
	"github.com/syncloud/platform/snap/model"
)

var ErrBusy = errors.New("another update is in progress")

type ChangesSource interface {
	Changes() (*model.InstallerStatus, error)
}

type UnitStateSource interface {
	Active(unit string) (bool, error)
}

type Guard struct {
	changes ChangesSource
	units   UnitStateSource
}

func NewGuard(changes ChangesSource, units UnitStateSource) *Guard {
	return &Guard{changes: changes, units: units}
}

func (g *Guard) SnapdUsable() error {
	active, err := g.units.Active(snap.SnapdUpgradeUnit)
	if err != nil {
		return err
	}
	if active {
		return fmt.Errorf("%w: snapd upgrade", ErrBusy)
	}
	return nil
}

func (g *Guard) Idle() error {
	var running []string
	changes, err := g.changes.Changes()
	if err != nil {
		return err
	}
	if changes.IsRunning {
		running = append(running, "snap change")
	}
	active, err := g.units.Active(snap.SnapdUpgradeUnit)
	if err != nil {
		return err
	}
	if active {
		running = append(running, "snapd upgrade")
	}
	active, err = g.units.Active(distro.UpgradeUnit)
	if err != nil {
		return err
	}
	if active {
		running = append(running, "os upgrade")
	}
	if len(running) > 0 {
		return fmt.Errorf("%w: %s", ErrBusy, strings.Join(running, ", "))
	}
	return nil
}
