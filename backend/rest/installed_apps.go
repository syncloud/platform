package rest

import snapmodel "github.com/syncloud/platform/snap/model"

type InstalledApps interface {
	InstalledUserApps() ([]snapmodel.SyncloudApp, error)
}
