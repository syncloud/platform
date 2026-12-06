package update

import "github.com/syncloud/platform/distro"

type OsUpgraderStub struct {
	target  string
	started []string
}

func (o *OsUpgraderStub) Status() (*distro.Status, error) {
	if o.target == "" {
		return &distro.Status{Release: distro.Release{Codename: "bookworm"}}, nil
	}
	return &distro.Status{Release: distro.Release{Codename: "buster"}, Target: o.target}, nil
}

func (o *OsUpgraderStub) Start(target string) error {
	o.started = append(o.started, target)
	return nil
}
