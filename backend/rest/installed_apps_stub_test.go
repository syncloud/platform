package rest

import snapmodel "github.com/syncloud/platform/snap/model"

type installedAppsStub struct {
	ids []string
}

func (s *installedAppsStub) InstalledUserApps() ([]snapmodel.SyncloudApp, error) {
	var apps []snapmodel.SyncloudApp
	for _, id := range s.ids {
		apps = append(apps, snapmodel.SyncloudApp{Id: id})
	}
	return apps, nil
}
