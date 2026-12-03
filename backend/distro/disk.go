package distro

import "syscall"

type Disk struct {
}

func NewDisk() *Disk {
	return &Disk{}
}

func (d *Disk) Free(path string) (uint64, error) {
	var stat syscall.Statfs_t
	err := syscall.Statfs(path, &stat)
	if err != nil {
		return 0, err
	}
	return stat.Bavail * uint64(stat.Bsize), nil
}
