package redirect

type OsUpgradeReportStub struct {
	reason string
}

func (r *OsUpgradeReportStub) Get() string {
	return r.reason
}
