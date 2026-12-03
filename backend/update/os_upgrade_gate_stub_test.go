package update

type OsUpgradeGateStub struct {
	target string
}

func (g *OsUpgradeGateStub) OsUpgradeTarget() string {
	return g.target
}
