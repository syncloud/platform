package storage

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/syncloud/platform/log"
	"github.com/syncloud/platform/storage/model"
)

func loggedDisks(steps *StepLog, allDisks []model.Disk) *Disks {
	return NewDisks(&DisksConfigStub{diskDir: "externaldisk"}, &LoggingTriggerStub{steps}, &LsblkDisksStub{disks: allDisks},
		&LoggingSystemdStub{steps}, &DisksFreeSpaceCheckerStub{}, &LoggingLinkerStub{steps}, &DisksExecutorStub{},
		&LoggingBtrfsDisksStub{steps}, &BtrfsDiskStatsStub{}, log.Default())
}

func TestDisks_ActivateDisks_AddDiskToActivePool_KeepsDataLinked(t *testing.T) {
	steps := &StepLog{}
	disks := loggedDisks(steps, []model.Disk{
		{Device: "/dev/sda", Active: true, Uuid: "uuid1"},
		{Device: "/dev/sdb"},
	})
	err := disks.ActivateDisks([]string{"/dev/sda", "/dev/sdb"}, false)
	assert.Nil(t, err)
	assert.Equal(t, []string{"update /dev/sda -> /dev/sda,/dev/sdb uuid1"}, steps.steps)
}

func TestDisks_ActivateDisks_RemoveDiskFromActivePool_KeepsDataLinked(t *testing.T) {
	steps := &StepLog{}
	disks := loggedDisks(steps, []model.Disk{
		{Device: "/dev/sda", Active: true, Uuid: "uuid1"},
		{Device: "/dev/sdb", Active: true, Uuid: "uuid1"},
	})
	err := disks.ActivateDisks([]string{"/dev/sda"}, false)
	assert.Nil(t, err)
	assert.Equal(t, []string{"update /dev/sda,/dev/sdb -> /dev/sda uuid1"}, steps.steps)
}

func TestDisks_ActivateDisks_InactivePoolWithNewDisk_AddsItAfterDataIsLinked(t *testing.T) {
	steps := &StepLog{}
	disks := loggedDisks(steps, []model.Disk{
		{Device: "/dev/sda", Uuid: "uuid1"},
		{Device: "/dev/sdb"},
	})
	err := disks.ActivateDisks([]string{"/dev/sda", "/dev/sdb"}, false)
	assert.Nil(t, err)
	assert.Equal(t, []string{
		"relink internaldisk", "event", "unmount",
		"update  -> /dev/sda uuid1",
		"relink externaldisk", "event",
		"update /dev/sda -> /dev/sda,/dev/sdb uuid1",
	}, steps.steps)
}

func TestDisks_ActivateDisks_InactivePool_Mounts(t *testing.T) {
	steps := &StepLog{}
	disks := loggedDisks(steps, []model.Disk{
		{Device: "/dev/sda", Uuid: "uuid1"},
		{Device: "/dev/sdb", Uuid: "uuid1"},
	})
	err := disks.ActivateDisks([]string{"/dev/sda", "/dev/sdb"}, false)
	assert.Nil(t, err)
	assert.Equal(t, []string{
		"relink internaldisk", "event", "unmount",
		"update  -> /dev/sda,/dev/sdb uuid1",
		"relink externaldisk", "event",
	}, steps.steps)
}

func TestDisks_ActivateDisks_DifferentFilesystems_RefusedBeforeDeactivating(t *testing.T) {
	steps := &StepLog{}
	disks := loggedDisks(steps, []model.Disk{
		{Device: "/dev/sda", Uuid: "uuid1"},
		{Device: "/dev/sdb", Uuid: "uuid2"},
	})
	err := disks.ActivateDisks([]string{"/dev/sda", "/dev/sdb"}, false)
	assert.ErrorContains(t, err, "different filesystems")
	assert.Equal(t, err, disks.GetLastError())
	assert.Empty(t, steps.steps)
}

func TestDisks_ActivateDisks_NoFilesystem_RefusedBeforeDeactivating(t *testing.T) {
	steps := &StepLog{}
	disks := loggedDisks(steps, []model.Disk{
		{Device: "/dev/sda"},
	})
	err := disks.ActivateDisks([]string{"/dev/sda"}, false)
	assert.ErrorContains(t, err, "cannot find existing uuid")
	assert.Empty(t, steps.steps)
}
