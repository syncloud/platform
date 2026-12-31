package cron

import "time"

type StorageCheckConfigStub struct {
	times map[string]time.Time
}

func (c *StorageCheckConfigStub) GetStorageCheckTime(check string) time.Time {
	return c.times[check]
}

func (c *StorageCheckConfigStub) SetStorageCheckTime(check string, time time.Time) error {
	c.times[check] = time
	return nil
}
