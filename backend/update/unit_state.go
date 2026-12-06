package update

import (
	"strings"

	"github.com/syncloud/platform/cli"
)

type UnitState struct {
	executor cli.Executor
}

func NewUnitState(executor cli.Executor) *UnitState {
	return &UnitState{executor: executor}
}

func (u *UnitState) Active(unit string) (bool, error) {
	output, err := u.executor.CombinedOutput("systemctl", "show", "--property=ActiveState", "--value", unit)
	if err != nil {
		return false, err
	}
	state := strings.TrimSpace(string(output))
	return state == "active" || state == "activating" || state == "deactivating", nil
}
