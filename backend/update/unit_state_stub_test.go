package update

type UnitStateStub struct {
	active []string
}

func (u *UnitStateStub) Active(unit string) (bool, error) {
	for _, a := range u.active {
		if a == unit {
			return true, nil
		}
	}
	return false, nil
}
