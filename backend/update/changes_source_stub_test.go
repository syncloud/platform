package update

import "github.com/syncloud/platform/snap/model"

type ChangesSourceStub struct {
	running bool
}

func (c *ChangesSourceStub) Changes() (*model.InstallerStatus, error) {
	return &model.InstallerStatus{IsRunning: c.running}, nil
}
