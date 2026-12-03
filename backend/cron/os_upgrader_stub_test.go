package cron

import "github.com/syncloud/platform/distro"

type OsUpgraderStub struct {
	status   *distro.Status
	started  int
	target   string
	rebooted int
}

func (u *OsUpgraderStub) Status() (*distro.Status, error) {
	return u.status, nil
}

func (u *OsUpgraderStub) Start(target string) error {
	u.started++
	u.target = target
	return nil
}

func (u *OsUpgraderStub) Reboot() error {
	u.rebooted++
	return nil
}
