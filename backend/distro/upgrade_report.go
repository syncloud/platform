package distro

import "sync/atomic"

type UpgradeReport struct {
	reason atomic.Value
}

func NewUpgradeReport() *UpgradeReport {
	return &UpgradeReport{}
}

func (r *UpgradeReport) Set(reason string) {
	r.reason.Store(reason)
}

func (r *UpgradeReport) Get() string {
	reason, _ := r.reason.Load().(string)
	return reason
}
