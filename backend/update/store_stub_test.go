package update

import "github.com/syncloud/platform/snap/model"

type StoreStub struct {
	installed  string
	current    string
	installer  model.InstallerInfo
	upgraded   []string
	upgradeErr error
}

func (s *StoreStub) Find(_ string) (*model.SyncloudAppVersions, error) {
	return &model.SyncloudAppVersions{InstalledVersion: &s.installed, CurrentVersion: &s.current}, nil
}

func (s *StoreStub) Upgrade(name string) error {
	s.upgraded = append(s.upgraded, name)
	return s.upgradeErr
}

func (s *StoreStub) Installer() (*model.InstallerInfo, error) {
	return &s.installer, nil
}
