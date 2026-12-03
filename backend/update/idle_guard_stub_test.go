package update

type IdleGuardStub struct {
	err error
}

func (g *IdleGuardStub) Idle() error {
	return g.err
}
