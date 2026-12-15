package cron

type OsUpgradeReportStub struct {
	reason string
}

func (r *OsUpgradeReportStub) Set(reason string) {
	r.reason = reason
}
