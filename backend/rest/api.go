package rest

import (
	"fmt"
	"github.com/gorilla/mux"
	"github.com/syncloud/platform/rest/model"
	"go.uber.org/zap"
	"net"
	"net/http"
)

type DeviceUserConfig interface {
	GetDeviceDomain() string
	GetDkimKey() *string
	SetDkimKey(key *string) error
	Url(app string) string
	AppDomain(app string) string
	IsMailRelayEnabled() bool
	IsRelayEnabled() bool
	GetDomainUpdateToken() *string
	SetMailInboundSocket(socket *string) error
}

type DeviceRedirect interface {
	UserEmail() *string
	Domain() string
}

type Storage interface {
	InitAppStorageOwner(app, owner string) (string, error)
	GetAppStorageDir(app string) string
}

type Systemd interface {
	RestartService(service string) error
}

type Relay interface {
	Apply(relayEnabled bool) error
}

type WebAuth interface {
	RegisterOIDCClient(id string, redirectURIs []string, requirePkce bool, tokenEndpointAuthMethod string) (string, error)
}

type Api struct {
	userConfig DeviceUserConfig
	redirect   DeviceRedirect
	storage    Storage
	systemd    Systemd
	mw         *Middleware
	network    string
	address    string
	webAuth    WebAuth
	relay      Relay
	logger     *zap.Logger
}

func NewApi(userConfig DeviceUserConfig, redirect DeviceRedirect, storage Storage, systemd Systemd,
	middleware *Middleware, network string, address string,
	webAuth WebAuth, relay Relay, logger *zap.Logger) *Api {
	return &Api{
		userConfig: userConfig,
		redirect:   redirect,
		storage:    storage,
		systemd:    systemd,
		mw:         middleware,
		network:    network,
		address:    address,
		webAuth:    webAuth,
		relay:      relay,
		logger:     logger,
	}
}

func (a *Api) Start() error {
	listener, err := net.Listen(a.network, a.address)
	if err != nil {
		return err
	}

	r := mux.NewRouter()
	r.HandleFunc("/app/install_path", a.mw.Handle(a.AppInstallPath)).Methods("GET")
	r.HandleFunc("/app/data_path", a.mw.Handle(a.AppDataPath)).Methods("GET")
	r.HandleFunc("/app/url", a.mw.Handle(a.AppUrl)).Methods("GET")
	r.HandleFunc("/app/domain_name", a.mw.Handle(a.AppDomainName)).Methods("GET")
	r.HandleFunc("/app/device_domain_name", a.mw.Handle(a.AppDeviceDomainName)).Methods("GET")
	r.HandleFunc("/app/init_storage", a.mw.Handle(a.AppInitStorage)).Methods("POST")
	r.HandleFunc("/config/get_dkim_key", a.mw.Handle(a.ConfigGetDkimKey)).Methods("GET")
	r.HandleFunc("/config/set_dkim_key", a.mw.Handle(a.ConfigSetDkimKey)).Methods("POST")
	r.HandleFunc("/mail/relay", a.mw.Handle(a.MailRelay)).Methods("GET")
	r.HandleFunc("/service/restart", a.mw.Handle(a.ServiceRestart)).Methods("POST")
	r.HandleFunc("/app/storage_dir", a.mw.Handle(a.AppStorageDir)).Methods("GET")
	r.HandleFunc("/user/email", a.mw.Handle(a.UserEmail)).Methods("GET")
	r.HandleFunc("/oidc/register", a.mw.Handle(a.RegisterOIDCClient)).Methods("POST")
	r.HandleFunc("/mail/inbound/register", a.mw.Handle(a.RegisterMailInbound)).Methods("POST")
	r.HandleFunc("/mail/inbound/unregister", a.mw.Handle(a.UnregisterMailInbound)).Methods("POST")
	r.NotFoundHandler = http.HandlerFunc(a.mw.NotFoundHandler)

	r.Use(a.mw.JsonHeader)

	fmt.Println("Started api")
	_ = http.Serve(listener, r)
	return nil
}

func (a *Api) AppInstallPath(req *http.Request) (interface{}, error) {
	keys, ok := req.URL.Query()["name"]
	if !ok {
		return nil, fmt.Errorf("no name")
	}
	return fmt.Sprintf("/snap/%s/current", keys[0]), nil
}

func (a *Api) AppDataPath(req *http.Request) (interface{}, error) {
	keys, ok := req.URL.Query()["name"]
	if !ok {
		return nil, fmt.Errorf("no name")
	}
	return fmt.Sprintf("/var/snap/%s/common", keys[0]), nil
}

func (a *Api) AppUrl(req *http.Request) (interface{}, error) {
	keys, ok := req.URL.Query()["name"]
	if !ok {
		return nil, fmt.Errorf("no name")
	}
	return a.userConfig.Url(keys[0]), nil
}

func (a *Api) AppDomainName(req *http.Request) (interface{}, error) {
	keys, ok := req.URL.Query()["name"]
	if !ok {
		return nil, fmt.Errorf("no name")
	}
	return a.userConfig.AppDomain(keys[0]), nil
}

func (a *Api) AppDeviceDomainName(_ *http.Request) (interface{}, error) {
	return a.userConfig.GetDeviceDomain(), nil
}

func (a *Api) AppInitStorage(req *http.Request) (interface{}, error) {
	err := req.ParseForm()
	if err != nil {
		return nil, err
	}
	return a.storage.InitAppStorageOwner(req.FormValue("app_name"), req.FormValue("user_name"))
}

func (a *Api) RegisterOIDCClient(req *http.Request) (interface{}, error) {
	err := req.ParseForm()
	if err != nil {
		return nil, err
	}
	redirectURIs := req.Form["redirect_uri"]
	password, err := a.webAuth.RegisterOIDCClient(
		req.FormValue("id"),
		redirectURIs,
		req.FormValue("require_pkce") == "true",
		req.FormValue("token_endpoint_auth_method"),
	)
	return password, err
}

func (a *Api) RegisterMailInbound(req *http.Request) (interface{}, error) {
	if err := req.ParseForm(); err != nil {
		return nil, err
	}
	socket := req.FormValue("socket")
	if socket == "" {
		return nil, fmt.Errorf("socket is required")
	}
	if err := a.userConfig.SetMailInboundSocket(&socket); err != nil {
		return nil, err
	}
	return socket, a.relay.Apply(a.userConfig.IsRelayEnabled())
}

func (a *Api) UnregisterMailInbound(_ *http.Request) (interface{}, error) {
	if err := a.userConfig.SetMailInboundSocket(nil); err != nil {
		return nil, err
	}
	return "unregistered", a.relay.Apply(a.userConfig.IsRelayEnabled())
}

func (a *Api) ConfigGetDkimKey(_ *http.Request) (interface{}, error) {
	return a.userConfig.GetDkimKey(), nil
}

func (a *Api) MailRelay(_ *http.Request) (interface{}, error) {
	token := a.userConfig.GetDomainUpdateToken()
	if !a.userConfig.IsMailRelayEnabled() || token == nil {
		return &model.MailRelayCredentials{Enabled: false}, nil
	}
	return &model.MailRelayCredentials{
		Enabled:  true,
		Host:     fmt.Sprintf("mail-relay.%s", a.redirect.Domain()),
		Port:     465,
		Login:    a.userConfig.GetDeviceDomain(),
		Password: *token,
	}, nil
}

func (a *Api) ConfigSetDkimKey(req *http.Request) (interface{}, error) {
	err := req.ParseForm()
	if err != nil {
		return nil, err
	}
	key := req.FormValue("dkim_key")
	err = a.userConfig.SetDkimKey(&key)
	if err != nil {
		return nil, err
	}
	return "OK", nil
}

func (a *Api) ServiceRestart(req *http.Request) (interface{}, error) {
	err := req.ParseForm()
	if err != nil {
		return nil, err
	}
	err = a.systemd.RestartService(req.FormValue("name"))
	return "OK", err
}

func (a *Api) AppStorageDir(req *http.Request) (interface{}, error) {
	keys, ok := req.URL.Query()["name"]
	if !ok {
		return nil, fmt.Errorf("no name")
	}
	return a.storage.GetAppStorageDir(keys[0]), nil
}

func (a *Api) UserEmail(_ *http.Request) (interface{}, error) {
	return a.redirect.UserEmail(), nil
}
