package storage

import (
	"fmt"
	"github.com/syncloud/platform/cli"
	"github.com/syncloud/platform/storage/model"
	"go.uber.org/zap"
	"golang.org/x/exp/slices"
	"strings"
)

const ExtendableFreePercent = 10

var supportedFilesystems []string

func init() {
	supportedFilesystems = []string{"ext2", "ext3", "ext4", "raid", "btrfs"}
}

type Disks struct {
	config           DisksConfig
	trigger          DisksEventTrigger
	lsblk            DisksLsblk
	systemd          DisksSystemd
	freeSpaceChecker DisksFreeSpaceChecker
	linker           DisksLinker
	executor         cli.Executor
	btrfs            BtrfsDisks
	btrfsStats       BtrfsDiskStats
	lastError        error
	logger           *zap.Logger
}

type DisksLsblk interface {
	AvailableDisks() ([]model.Disk, error)
	AllDisks() ([]model.Disk, error)
	FindPartitionByDevice(device string) (*model.Partition, error)
}

type DisksConfig interface {
	DiskLink() string
	InternalDiskDir() string
	ExternalDiskDir() string
}

type DisksEventTrigger interface {
	RunDiskChangeEvent() error
}

type DisksSystemd interface {
	RemoveMount() error
	AddMount(device string) error
}

type DisksLinker interface {
	RelinkDisk(link string, target string) error
}

type DisksFreeSpaceChecker interface {
	HasFreeSpace(device string) (bool, error)
}

type BtrfsDisks interface {
	Update(existingDevices []string, newDevices []string, uuid string, format bool) (string, error)
}

type BtrfsDiskStats interface {
	Profiles(uuid string) (model.RaidProfiles, error)
	Devices() ([]model.BtrfsDevice, error)
}

func NewDisks(
	config DisksConfig,
	trigger DisksEventTrigger,
	lsblk DisksLsblk,
	systemd DisksSystemd,
	freeSpaceChecker DisksFreeSpaceChecker,
	linker DisksLinker,
	executor cli.Executor,
	btrfs BtrfsDisks,
	btrfsStats BtrfsDiskStats,
	logger *zap.Logger) *Disks {

	return &Disks{
		config:           config,
		systemd:          systemd,
		trigger:          trigger,
		lsblk:            lsblk,
		freeSpaceChecker: freeSpaceChecker,
		linker:           linker,
		executor:         executor,
		btrfs:            btrfs,
		btrfsStats:       btrfsStats,
		logger:           logger,
	}
}

func (d *Disks) RootPartition() (*model.Partition, error) {
	disks, err := d.lsblk.AllDisks()
	if err != nil {
		return nil, err
	}

	for _, disk := range disks {
		partition := disk.FindRootPartition()
		if partition != nil {
			extendable, err := d.freeSpaceChecker.HasFreeSpace(disk.Device)
			if err != nil {
				return nil, err
			}
			partition.Extendable = extendable
			return partition, nil
		}
	}
	return &model.Partition{Size: "0", Device: "unknown", MountPoint: "/", Active: true, FsType: "unknown"}, nil

}

func (d *Disks) AvailableDisks() ([]model.Disk, error) {
	disks, err := d.lsblk.AvailableDisks()
	if err != nil {
		return nil, err
	}
	devices := make(map[string]model.BtrfsDevice)
	if d.anyActive(disks) {
		btrfsDevices, err := d.btrfsStats.Devices()
		if err != nil {
			d.logger.Info("unable to get btrfs device stats", zap.Error(err))
		}
		for _, device := range btrfsDevices {
			devices[device.Device] = device
		}
	}
	for i, disk := range disks {
		if disk.Uuid != "" {
			profiles, err := d.btrfsStats.Profiles(disk.Uuid)
			if err != nil {
				d.logger.Info("unable to get raid mode", zap.String("device", disk.Device), zap.String("uuid", disk.Uuid))
			} else {
				disks[i].Raid = profiles.Data
				disks[i].RaidMetadata = profiles.Metadata
			}
		}
		if device, ok := devices[disk.Device]; ok {
			errors := device.Errors
			disks[i].Devid = device.Devid
			disks[i].Errors = &errors
			disks[i].HasErrors = errors.Any()
		}
	}
	return disks, nil
}

func (d *Disks) anyActive(disks []model.Disk) bool {
	for _, disk := range disks {
		if disk.Active {
			return true
		}
	}
	return false
}

func (d *Disks) ActivateDisks(newDevices []string, format bool) error {
	err := d.activateDisks(newDevices, format)
	d.lastError = err
	return err
}

func (d *Disks) activateDisks(newDevices []string, format bool) error {
	d.logger.Info("activate disks", zap.Strings("disks", newDevices), zap.Bool("format", format))
	if len(newDevices) < 1 {
		return fmt.Errorf("cannot activate 0 disks")
	}
	disks, err := d.lsblk.AllDisks()
	if err != nil {
		return err
	}

	existingDevices := d.activeDevices(disks)
	existingUuid := d.firstActiveUuid(newDevices, disks)

	if !format {
		if existingUuid != nil {
			_, err = d.btrfs.Update(existingDevices, newDevices, *existingUuid, false)
			return err
		}
		return d.activateExisting(newDevices, disks)
	}

	err = d.Deactivate()
	if err != nil {
		return err
	}

	newUuid := d.firstUuid(newDevices, disks)

	var uuid *string
	if existingUuid != nil {
		uuid = existingUuid
	} else if newUuid != nil {
		uuid = newUuid
	}

	uuidToUse := ""
	if uuid != nil {
		uuidToUse = *uuid
	}

	_, err = d.btrfs.Update(existingDevices, newDevices, uuidToUse, format)
	if err != nil {
		return err
	}
	return d.activateCommon()

}

func (d *Disks) activateExisting(newDevices []string, disks []model.Disk) error {
	uuid, err := d.selectedUuid(newDevices, disks)
	if err != nil {
		return err
	}
	err = d.Deactivate()
	if err != nil {
		return err
	}
	members := d.members(newDevices, disks, uuid)
	_, err = d.btrfs.Update(nil, members, uuid, false)
	if err != nil {
		return err
	}
	err = d.activateCommon()
	if err != nil {
		return err
	}
	if len(members) == len(newDevices) {
		return nil
	}
	_, err = d.btrfs.Update(members, newDevices, uuid, false)
	return err
}

func (d *Disks) selectedUuid(newDevices []string, disks []model.Disk) (string, error) {
	var uuids []string
	for _, disk := range disks {
		if slices.Contains(newDevices, disk.Device) && disk.Uuid != "" && !slices.Contains(uuids, disk.Uuid) {
			uuids = append(uuids, disk.Uuid)
		}
	}
	if len(uuids) == 0 {
		return "", fmt.Errorf("cannot find existing uuid to use")
	}
	if len(uuids) > 1 {
		return "", fmt.Errorf("the selected disks hold different filesystems (%s): activate the disks with your data first and add the others after, or initialize all of them", strings.Join(uuids, ", "))
	}
	return uuids[0], nil
}

func (d *Disks) members(newDevices []string, disks []model.Disk, uuid string) []string {
	var members []string
	for _, device := range newDevices {
		for _, disk := range disks {
			if disk.Device == device && disk.Uuid == uuid {
				members = append(members, device)
			}
		}
	}
	return members
}

func (d *Disks) activeDevices(disks []model.Disk) []string {
	var existingDevices []string
	for _, disk := range disks {
		if disk.Active {
			existingDevices = append(existingDevices, disk.Device)
		}
	}
	return existingDevices
}

func (d *Disks) firstActiveUuid(newDevices []string, disks []model.Disk) *string {
	for _, disk := range disks {
		if disk.Active {
			if slices.Contains(newDevices, disk.Device) {
				if disk.Uuid != "" {
					return &disk.Uuid
				}
			}
		}
	}
	return nil
}

func (d *Disks) firstUuid(newDevices []string, disks []model.Disk) *string {
	for _, disk := range disks {
		if slices.Contains(newDevices, disk.Device) {
			if disk.Uuid != "" {
				return &disk.Uuid
			}
		}
	}
	return nil
}

func (d *Disks) ActivatePartition(device string) error {
	d.logger.Info("activate partition", zap.String("disk", device))
	err := d.Deactivate()
	if err != nil {
		return err
	}

	partition, err := d.lsblk.FindPartitionByDevice(device)
	if err != nil {
		return err
	}
	fsType := partition.FsType
	if !slices.Contains(supportedFilesystems, fsType) {
		return fmt.Errorf("filesystem type is not supported: %s, use one of the following: %s", fsType, strings.Join(supportedFilesystems, ","))
	}
	err = d.systemd.AddMount(device)
	if err != nil {
		return err
	}

	return d.activateCommon()
}

func (d *Disks) activateCommon() error {

	err := d.linker.RelinkDisk(d.config.DiskLink(), d.config.ExternalDiskDir())
	if err != nil {
		return err
	}

	return d.trigger.RunDiskChangeEvent()
}

func (d *Disks) Deactivate() error {
	d.logger.Info("deactivate disk")
	err := d.linker.RelinkDisk(d.config.DiskLink(), d.config.InternalDiskDir())
	if err != nil {
		return err
	}
	err = d.trigger.RunDiskChangeEvent()
	if err != nil {
		d.logger.Error("some disk events produced errors", zap.Error(err))
	}
	err = d.systemd.RemoveMount()
	if err != nil {
		return err
	}
	return nil
}

func (d *Disks) GetLastError() error {
	return d.lastError
}

func (d *Disks) ClearLastError() {
	d.lastError = nil
}
