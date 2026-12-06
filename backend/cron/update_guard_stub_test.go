package cron

type UpdateGuardStub struct {
	err error
}

func (g *UpdateGuardStub) Idle() error {
	return g.err
}
