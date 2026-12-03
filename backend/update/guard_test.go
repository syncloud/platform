package update

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/syncloud/platform/distro"
	"github.com/syncloud/platform/snap"
)

func TestGuard_Idle(t *testing.T) {
	assert.NoError(t, NewGuard(&ChangesSourceStub{}, &UnitStateStub{}).Idle())
}

func TestGuard_SnapChange(t *testing.T) {
	err := NewGuard(&ChangesSourceStub{running: true}, &UnitStateStub{}).Idle()
	assert.ErrorIs(t, err, ErrBusy)
	assert.Contains(t, err.Error(), "snap change")
}

func TestGuard_SnapdUpgrade(t *testing.T) {
	err := NewGuard(&ChangesSourceStub{}, &UnitStateStub{active: []string{snap.SnapdUpgradeUnit}}).Idle()
	assert.ErrorIs(t, err, ErrBusy)
	assert.Contains(t, err.Error(), "snapd upgrade")
}

func TestGuard_OsUpgrade(t *testing.T) {
	err := NewGuard(&ChangesSourceStub{}, &UnitStateStub{active: []string{distro.UpgradeUnit}}).Idle()
	assert.ErrorIs(t, err, ErrBusy)
	assert.Contains(t, err.Error(), "os upgrade")
}

func TestGuard_SnapdUsable(t *testing.T) {
	assert.NoError(t, NewGuard(&ChangesSourceStub{running: true}, &UnitStateStub{active: []string{distro.UpgradeUnit}}).SnapdUsable())
	assert.ErrorIs(t, NewGuard(&ChangesSourceStub{}, &UnitStateStub{active: []string{snap.SnapdUpgradeUnit}}).SnapdUsable(), ErrBusy)
}
