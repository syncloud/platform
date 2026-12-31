package rest

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"

	"github.com/syncloud/platform/rest/model"
)

type DefaultApp struct {
	config    DefaultAppConfig
	apps      InstalledApps
	publicWeb PublicWebConfig
	auth      AuthConfig
}

func NewDefaultApp(config DefaultAppConfig, apps InstalledApps, publicWeb PublicWebConfig, auth AuthConfig) *DefaultApp {
	return &DefaultApp{
		config:    config,
		apps:      apps,
		publicWeb: publicWeb,
		auth:      auth,
	}
}

func (d *DefaultApp) Get(_ *http.Request) (interface{}, error) {
	return d.response(), nil
}

func (d *DefaultApp) Set(req *http.Request) (interface{}, error) {
	var request model.DefaultApp
	err := json.NewDecoder(req.Body).Decode(&request)
	if err != nil {
		return nil, model.BadRequest(errors.New("default app request is wrong"))
	}
	if request.App != "" {
		err = d.checkInstalled(request.App)
		if err != nil {
			return nil, err
		}
	}
	previous := d.config.GetDefaultApp()
	err = d.config.SetDefaultApp(request.App)
	if err != nil {
		return nil, err
	}
	err = d.publicWeb.InitConfig()
	if err != nil {
		return nil, err
	}
	err = d.publicWeb.ReloadPublic()
	if err != nil {
		return nil, err
	}
	err = d.updateAuth(previous, request.App)
	if err != nil {
		return nil, err
	}
	return d.response(), nil
}

func (d *DefaultApp) updateAuth(apps ...string) error {
	for _, app := range apps {
		client, err := d.auth.IsOIDCClient(app)
		if err != nil {
			return err
		}
		if client {
			err = d.auth.InitConfig()
			if err != nil {
				return err
			}
			return d.auth.WaitForReady()
		}
	}
	return nil
}

func (d *DefaultApp) response() *model.DefaultAppResponse {
	return &model.DefaultAppResponse{App: d.config.GetDefaultApp(), Url: d.config.Url("www")}
}

func (d *DefaultApp) checkInstalled(app string) error {
	apps, err := d.apps.InstalledUserApps()
	if err != nil {
		return err
	}
	for _, installed := range apps {
		if installed.Id == app {
			return nil
		}
	}
	return model.BadRequest(fmt.Errorf("%s is not installed", app))
}
