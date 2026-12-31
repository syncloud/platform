package storage

import "github.com/syncloud/platform/storage/model"

type CheckConfigStub struct {
	schedule          model.CheckSchedule
	errorsResetMarker string
}

func (c *CheckConfigStub) StorageCheckSchedule() model.CheckSchedule {
	return c.schedule
}

func (c *CheckConfigStub) SetStorageCheckSchedule(schedule model.CheckSchedule) error {
	c.schedule = schedule
	return nil
}

func (c *CheckConfigStub) StorageErrorsResetMarker() string {
	return c.errorsResetMarker
}

func (c *CheckConfigStub) SetStorageErrorsResetMarker(marker string) error {
	c.errorsResetMarker = marker
	return nil
}
