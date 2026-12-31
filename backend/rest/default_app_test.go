package rest

import (
	"errors"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/syncloud/platform/rest/model"
)

func newDefaultApp(app string, installed ...string) (*DefaultApp, *defaultAppConfigStub, *publicWebConfigStub, *authConfigStub) {
	config := &defaultAppConfigStub{app: app}
	publicWeb := &publicWebConfigStub{config: config}
	auth := &authConfigStub{config: config, clients: []string{"nextcloud", "wordpress"}}
	return NewDefaultApp(config, &installedAppsStub{ids: installed}, publicWeb, auth), config, publicWeb, auth
}

func TestDefaultApp_Get(t *testing.T) {
	defaultApp, _, _, _ := newDefaultApp("wordpress", "wordpress")
	response, err := defaultApp.Get(nil)
	assert.NoError(t, err)
	assert.Equal(t, &model.DefaultAppResponse{App: "wordpress", Url: "https://www.example.com"}, response)
}

func TestDefaultApp_SetAppliesToWebAndAuth(t *testing.T) {
	defaultApp, config, publicWeb, auth := newDefaultApp("", "nextcloud", "wordpress")
	response, err := defaultApp.Set(httptest.NewRequest("POST", "/rest/default_app", strings.NewReader(`{"app":"wordpress"}`)))
	assert.NoError(t, err)
	assert.Equal(t, &model.DefaultAppResponse{App: "wordpress", Url: "https://www.example.com"}, response)
	assert.Equal(t, "wordpress", config.app)
	assert.Equal(t, []string{"wordpress"}, publicWeb.renderedFor)
	assert.Equal(t, 1, publicWeb.reloads)
	assert.Equal(t, []string{"wordpress"}, auth.renderedFor)
	assert.Equal(t, 1, auth.waits)
}

func TestDefaultApp_SetNone(t *testing.T) {
	defaultApp, config, publicWeb, auth := newDefaultApp("wordpress", "wordpress")
	_, err := defaultApp.Set(httptest.NewRequest("POST", "/rest/default_app", strings.NewReader(`{"app":""}`)))
	assert.NoError(t, err)
	assert.Equal(t, "", config.app)
	assert.Equal(t, []string{""}, publicWeb.renderedFor)
	assert.Equal(t, []string{""}, auth.renderedFor)
}

func TestDefaultApp_RefusesAppThatIsNotInstalled(t *testing.T) {
	defaultApp, config, publicWeb, auth := newDefaultApp("wordpress", "wordpress")
	_, err := defaultApp.Set(httptest.NewRequest("POST", "/rest/default_app", strings.NewReader(`{"app":"nextcloud"}`)))
	assert.EqualError(t, err, "nextcloud is not installed")
	assert.Equal(t, "wordpress", config.app)
	assert.Empty(t, publicWeb.renderedFor)
	assert.Zero(t, publicWeb.reloads)
	assert.Empty(t, auth.renderedFor)
}

func TestDefaultApp_RefusesBadRequest(t *testing.T) {
	defaultApp, config, _, _ := newDefaultApp("wordpress", "wordpress")
	_, err := defaultApp.Set(httptest.NewRequest("POST", "/rest/default_app", strings.NewReader(`{`)))
	assert.EqualError(t, err, "default app request is wrong")
	assert.Equal(t, "wordpress", config.app)
}

func TestDefaultApp_LeavesAuthAloneWithoutOIDCClients(t *testing.T) {
	defaultApp, config, publicWeb, auth := newDefaultApp("", "files", "notes")
	_, err := defaultApp.Set(httptest.NewRequest("POST", "/rest/default_app", strings.NewReader(`{"app":"files"}`)))
	assert.NoError(t, err)
	_, err = defaultApp.Set(httptest.NewRequest("POST", "/rest/default_app", strings.NewReader(`{"app":"notes"}`)))
	assert.NoError(t, err)
	assert.Equal(t, "notes", config.app)
	assert.Equal(t, []string{"files", "notes"}, publicWeb.renderedFor)
	assert.Empty(t, auth.renderedFor)
	assert.Zero(t, auth.waits)
}

func TestDefaultApp_RewritesAuthWhenTheOIDCClientStopsBeingDefault(t *testing.T) {
	defaultApp, _, _, auth := newDefaultApp("wordpress", "files", "wordpress")
	_, err := defaultApp.Set(httptest.NewRequest("POST", "/rest/default_app", strings.NewReader(`{"app":"files"}`)))
	assert.NoError(t, err)
	assert.Equal(t, []string{"files"}, auth.renderedFor)
	assert.Equal(t, 1, auth.waits)
}

func TestDefaultApp_ReturnsTheErrorWhenTheChoiceCannotBeSaved(t *testing.T) {
	defaultApp, config, publicWeb, auth := newDefaultApp("", "wordpress")
	config.err = errors.New("unable to save platform.default_app: database is locked")
	_, err := defaultApp.Set(httptest.NewRequest("POST", "/rest/default_app", strings.NewReader(`{"app":"wordpress"}`)))
	assert.EqualError(t, err, "unable to save platform.default_app: database is locked")
	assert.Equal(t, "", config.app)
	assert.Empty(t, publicWeb.renderedFor)
	assert.Zero(t, publicWeb.reloads)
	assert.Empty(t, auth.renderedFor)
}
