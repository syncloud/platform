package rest

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/gorilla/mux"
	"github.com/syncloud/platform/access"
	"github.com/syncloud/platform/auth"
	"github.com/syncloud/platform/backup"
	"github.com/syncloud/platform/config"
	"github.com/syncloud/platform/distro"
	"github.com/syncloud/platform/event"
	"github.com/syncloud/platform/health"
	"github.com/syncloud/platform/identification"
	"github.com/syncloud/platform/job"
	"github.com/syncloud/platform/network"
	"github.com/syncloud/platform/redirect"
	"github.com/syncloud/platform/rest/model"
	"github.com/syncloud/platform/session"
	"github.com/syncloud/platform/snap"
	"github.com/syncloud/platform/storage"
	storagemodel "github.com/syncloud/platform/storage/model"
	"github.com/syncloud/platform/support"
	"github.com/syncloud/platform/system"
	"github.com/syncloud/platform/systemd"
	"github.com/syncloud/platform/timezone"
	"github.com/syncloud/platform/update"
	"go.uber.org/zap"
	"net"
	"net/http"
	"net/url"
)

type Backend struct {
	JobMaster       *job.SingleJobMaster
	backup          *backup.Backup
	eventTrigger    *event.Trigger
	worker          *job.Worker
	redirect        *redirect.Service
	snapdUpgrader   *snap.Snapd
	storage         *storage.Storage
	identification  *identification.Parser
	activate        *Activate
	userConfig      *config.UserConfig
	redirectConfig  *config.Redirect
	certificate     *Certificate
	externalAddress *access.ExternalAddress
	snapd           *snap.Server
	changesClient   *snap.ChangesClient
	disks           *storage.Disks
	diskSpace       *storage.DiskSpace
	journalCtl      *systemd.Journal
	power           *system.Power
	uptime          *system.Uptime
	iface           *network.TcpInterfaces
	support         *support.Sender
	proxy           *Proxy
	customProxy     *CustomProxy
	defaultApp      *DefaultApp
	userManager     *auth.UserManager
	groupManager    *auth.GroupManager
	mw              *Middleware
	cookies         *session.Cookies
	oidc            *auth.OIDCService
	authelia        *auth.Authelia
	totp            *auth.TOTP
	passkeys        *auth.Passkeys
	timezone        *timezone.Applier
	health          *health.Health
	storageHealth   *storage.Health
	storageChecks   *storage.Checks
	storageAlerts   *storage.Alerts
	osUpgrader      *distro.Upgrader
	updateGuard     *update.Guard
	systemUpgrade   *update.System
	network         string
	address         string
	logger          *zap.Logger
}

func NewBackend(
	master *job.SingleJobMaster, backup *backup.Backup, eventTrigger *event.Trigger, worker *job.Worker,
	redirect *redirect.Service, snapdUpgrader *snap.Snapd, storageService *storage.Storage,
	identification *identification.Parser, activate *Activate, userConfig *config.UserConfig,
	redirectConfig *config.Redirect,
	certificate *Certificate, externalAddress *access.ExternalAddress, snapd *snap.Server,
	disks *storage.Disks, diskSpace *storage.DiskSpace, journalCtl *systemd.Journal, power *system.Power, uptime *system.Uptime,
	iface *network.TcpInterfaces, support *support.Sender, proxy *Proxy, customProxy *CustomProxy, defaultApp *DefaultApp,
	userManager *auth.UserManager, groupManager *auth.GroupManager, middleware *Middleware, cookies *session.Cookies, network string, address string,
	changesClient *snap.ChangesClient,
	oidcService *auth.OIDCService, authelia *auth.Authelia, totp *auth.TOTP, passkeys *auth.Passkeys,
	timezone *timezone.Applier,
	healthService *health.Health,
	storageHealth *storage.Health,
	storageChecks *storage.Checks,
	storageAlerts *storage.Alerts,
	osUpgrader *distro.Upgrader,
	updateGuard *update.Guard,
	systemUpgrade *update.System,
	logger *zap.Logger) *Backend {

	return &Backend{
		JobMaster:       master,
		backup:          backup,
		eventTrigger:    eventTrigger,
		worker:          worker,
		redirect:        redirect,
		snapdUpgrader:   snapdUpgrader,
		storage:         storageService,
		identification:  identification,
		activate:        activate,
		userConfig:      userConfig,
		redirectConfig:  redirectConfig,
		certificate:     certificate,
		externalAddress: externalAddress,
		snapd:           snapd,
		disks:           disks,
		diskSpace:       diskSpace,
		journalCtl:      journalCtl,
		power:           power,
		uptime:          uptime,
		iface:           iface,
		support:         support,
		proxy:           proxy,
		customProxy:     customProxy,
		defaultApp:      defaultApp,
		userManager:     userManager,
		groupManager:    groupManager,
		mw:              middleware,
		cookies:         cookies,
		oidc:            oidcService,
		authelia:        authelia,
		totp:            totp,
		passkeys:        passkeys,
		timezone:        timezone,
		health:          healthService,
		storageHealth:   storageHealth,
		storageChecks:   storageChecks,
		storageAlerts:   storageAlerts,
		osUpgrader:      osUpgrader,
		updateGuard:     updateGuard,
		systemUpgrade:   systemUpgrade,
		network:         network,
		address:         address,
		changesClient:   changesClient,
		logger:          logger,
	}
}

func (b *Backend) Start() error {
	listener, err := net.Listen(b.network, b.address)
	if err != nil {
		return err
	}

	go b.worker.Start()

	proxyRedirect, err := b.proxy.ProxyRedirect()
	if err != nil {
		return err
	}

	r := mux.NewRouter()
	//public
	r.HandleFunc("/rest/id", b.mw.Handle(b.Id)).Methods("GET")
	r.HandleFunc("/rest/activation/status", b.mw.Handle(b.IsActivated)).Methods("GET")

	r.HandleFunc("/rest/oidc/login", b.mw.FailIfNotActivated(b.OIDCLogin)).Methods("GET")
	r.HandleFunc("/rest/oidc/callback", b.mw.FailIfNotActivated(b.OIDCCallback)).Methods("GET")
	r.HandleFunc("/rest/login/token", b.mw.FailIfNotActivated(b.LoginToken)).Methods("POST")

	r.HandleFunc("/rest/redirect_info", b.mw.FailIfActivated(b.mw.Handle(b.RedirectInfo))).Methods("GET")
	r.PathPrefix("/rest/redirect/domain/availability").Handler(http.StripPrefix("/rest/redirect", NewFailIfActivatedHandler(b.userConfig, proxyRedirect)))
	r.HandleFunc("/rest/activate/managed", b.mw.FailIfActivated(b.mw.Handle(b.activate.Managed))).Methods("POST")
	r.HandleFunc("/rest/activate/custom", b.mw.FailIfActivated(b.mw.Handle(b.activate.Custom))).Methods("POST")

	r.HandleFunc("/rest/user", b.mw.FailIfNotActivated(b.mw.SecuredHandle(b.User))).Methods("GET")
	r.HandleFunc("/rest/users", b.mw.FailIfNotActivated(b.mw.AdminSecuredHandle(b.Users))).Methods("GET")
	r.HandleFunc("/rest/users/add", b.mw.FailIfNotActivated(b.mw.AdminSecuredHandle(b.UserAdd))).Methods("POST")
	r.HandleFunc("/rest/users/remove", b.mw.FailIfNotActivated(b.mw.AdminSecuredHandle(b.UserRemove))).Methods("POST")
	r.HandleFunc("/rest/users/email", b.mw.FailIfNotActivated(b.mw.AdminSecuredHandle(b.UserSetEmail))).Methods("POST")
	r.HandleFunc("/rest/users/password", b.mw.FailIfNotActivated(b.mw.AdminSecuredHandle(b.UserSetPassword))).Methods("POST")
	r.HandleFunc("/rest/users/admin", b.mw.FailIfNotActivated(b.mw.AdminSecuredHandle(b.UserSetAdmin))).Methods("POST")
	r.HandleFunc("/rest/users/passkeys", b.mw.FailIfNotActivated(b.mw.AdminSecuredHandle(b.UserPasskeys))).Methods("GET")
	r.HandleFunc("/rest/users/passkeys/remove", b.mw.FailIfNotActivated(b.mw.AdminSecuredHandle(b.UserPasskeyRemove))).Methods("POST")
	r.HandleFunc("/rest/users/passkeys/reset", b.mw.FailIfNotActivated(b.mw.AdminSecuredHandle(b.UserPasskeysReset))).Methods("POST")
	r.HandleFunc("/rest/passkeys", b.mw.FailIfNotActivated(b.mw.SecuredHandle(b.Passkeys))).Methods("GET")
	r.HandleFunc("/rest/passkeys/remove", b.mw.FailIfNotActivated(b.mw.SecuredHandle(b.PasskeyRemove))).Methods("POST")
	r.HandleFunc("/rest/passkeys/reset", b.mw.FailIfNotActivated(b.mw.SecuredHandle(b.PasskeysReset))).Methods("POST")
	r.HandleFunc("/rest/groups", b.mw.FailIfNotActivated(b.mw.AdminSecuredHandle(b.Groups))).Methods("GET")
	r.HandleFunc("/rest/groups/add", b.mw.FailIfNotActivated(b.mw.AdminSecuredHandle(b.GroupAdd))).Methods("POST")
	r.HandleFunc("/rest/groups/remove", b.mw.FailIfNotActivated(b.mw.AdminSecuredHandle(b.GroupRemove))).Methods("POST")
	r.HandleFunc("/rest/groups/member/add", b.mw.FailIfNotActivated(b.mw.AdminSecuredHandle(b.GroupMemberAdd))).Methods("POST")
	r.HandleFunc("/rest/groups/member/remove", b.mw.FailIfNotActivated(b.mw.AdminSecuredHandle(b.GroupMemberRemove))).Methods("POST")
	r.HandleFunc("/rest/logout", b.mw.FailIfNotActivated(b.UserLogout)).Methods("POST", "GET")
	r.HandleFunc("/rest/2fa", b.mw.FailIfNotActivated(b.mw.AdminSecuredHandle(b.GetTwoFactorSettings))).Methods("GET")
	r.HandleFunc("/rest/2fa", b.mw.FailIfNotActivated(b.mw.AdminSecuredHandle(b.SetTwoFactorSettings))).Methods("POST")
	r.HandleFunc("/rest/2fa/totp", b.mw.FailIfNotActivated(b.mw.AdminSecuredHandle(b.GenerateTOTP))).Methods("POST")
	r.HandleFunc("/rest/timezone", b.mw.FailIfNotActivated(b.mw.AdminSecuredHandle(b.GetTimezone))).Methods("GET")
	r.HandleFunc("/rest/timezone", b.mw.FailIfNotActivated(b.mw.AdminSecuredHandle(b.SetTimezone))).Methods("POST")
	r.HandleFunc("/rest/time", b.mw.FailIfNotActivated(b.mw.AdminSecuredHandle(b.GetTime))).Methods("GET")
	r.HandleFunc("/rest/health/events", b.mw.FailIfNotActivated(b.mw.AdminSecuredHandle(b.HealthEvents))).Methods("GET")
	r.HandleFunc("/rest/health/metrics", b.mw.FailIfNotActivated(b.mw.AdminSecuredHandle(b.HealthMetrics))).Methods("GET")
	r.HandleFunc("/rest/job/status", b.mw.FailIfNotActivated(b.mw.AdminSecuredHandle(b.JobStatus))).Methods("GET")
	r.HandleFunc("/rest/backup/list", b.mw.FailIfNotActivated(b.mw.AdminSecuredHandle(b.BackupList))).Methods("GET")
	r.HandleFunc("/rest/backup/auto", b.mw.FailIfNotActivated(b.mw.AdminSecuredHandle(b.GetBackupAuto))).Methods("GET")
	r.HandleFunc("/rest/backup/auto", b.mw.FailIfNotActivated(b.mw.AdminSecuredHandle(b.SetBackupAuto))).Methods("POST")
	r.HandleFunc("/rest/backup/create", b.mw.FailIfNotActivated(b.mw.AdminSecuredHandle(b.BackupCreate))).Methods("POST")
	r.HandleFunc("/rest/backup/restore", b.mw.FailIfNotActivated(b.mw.AdminSecuredHandle(b.BackupRestore))).Methods("POST")
	r.HandleFunc("/rest/backup/remove", b.mw.FailIfNotActivated(b.mw.AdminSecuredHandle(b.BackupRemove))).Methods("POST")
	r.HandleFunc("/rest/upgrade", b.mw.FailIfNotActivated(b.mw.AdminSecuredHandle(b.SystemUpgrade))).Methods("POST")
	r.HandleFunc("/rest/upgrade", b.mw.FailIfNotActivated(b.mw.AdminSecuredHandle(b.SystemUpgradeProgress))).Methods("GET")
	r.HandleFunc("/rest/installer/upgrade", b.mw.FailIfNotActivated(b.mw.AdminSecuredHandle(b.InstallerUpgrade))).Methods("POST")
	r.HandleFunc("/rest/installer/version", b.mw.FailIfNotActivated(b.mw.AdminSecuredHandle(b.InstallerVersion))).Methods("GET")
	r.HandleFunc("/rest/os", b.mw.FailIfNotActivated(b.mw.AdminSecuredHandle(b.OsStatus))).Methods("GET")
	r.HandleFunc("/rest/installer/status", b.mw.FailIfNotActivated(b.mw.AdminSecuredHandle(b.InstallerStatus))).Methods("GET")
	r.HandleFunc("/rest/storage/boot_extend", b.mw.FailIfNotActivated(b.mw.AdminSecuredHandle(b.StorageBootExtend))).Methods("POST")
	r.HandleFunc("/rest/storage/boot/disk", b.mw.FailIfNotActivated(b.mw.AdminSecuredHandle(b.StorageBootDisk))).Methods("GET")
	r.HandleFunc("/rest/storage/deactivate", b.mw.FailIfNotActivated(b.mw.AdminSecuredHandle(b.StorageDiskDeactivate))).Methods("POST")
	r.HandleFunc("/rest/storage/activate/partition", b.mw.FailIfNotActivated(b.mw.AdminSecuredHandle(b.StorageActivatePartition))).Methods("POST")
	r.HandleFunc("/rest/storage/activate/disk", b.mw.FailIfNotActivated(b.mw.AdminSecuredHandle(b.StorageActivateDisks))).Methods("POST")
	r.HandleFunc("/rest/storage/error/last", b.mw.FailIfNotActivated(b.mw.AdminSecuredHandle(b.StorageLastError))).Methods("GET")
	r.HandleFunc("/rest/storage/error/clear", b.mw.FailIfNotActivated(b.mw.AdminSecuredHandle(b.StorageClearError))).Methods("POST")
	r.HandleFunc("/rest/storage/disks", b.mw.FailIfNotActivated(b.mw.AdminSecuredHandle(b.StorageDisks))).Methods("GET")
	r.HandleFunc("/rest/storage/space", b.mw.FailIfNotActivated(b.mw.AdminSecuredHandle(b.StorageSpace))).Methods("GET")
	r.HandleFunc("/rest/storage/health", b.mw.FailIfNotActivated(b.mw.AdminSecuredHandle(b.StorageHealth))).Methods("GET")
	r.HandleFunc("/rest/storage/check", b.mw.FailIfNotActivated(b.mw.AdminSecuredHandle(b.StorageCheck))).Methods("POST")
	r.HandleFunc("/rest/storage/check/smart", b.mw.FailIfNotActivated(b.mw.AdminSecuredHandle(b.StorageCheckSmart))).Methods("POST")
	r.HandleFunc("/rest/storage/check/schedule", b.mw.FailIfNotActivated(b.mw.AdminSecuredHandle(b.StorageCheckSchedule))).Methods("GET")
	r.HandleFunc("/rest/storage/check/schedule", b.mw.FailIfNotActivated(b.mw.AdminSecuredHandle(b.StorageCheckScheduleSave))).Methods("POST")
	r.HandleFunc("/rest/storage/alerts", b.mw.FailIfNotActivated(b.mw.AdminSecuredHandle(b.StorageAlerts))).Methods("GET")
	r.HandleFunc("/rest/storage/alerts/seen", b.mw.FailIfNotActivated(b.mw.AdminSecuredHandle(b.StorageAlertsSeen))).Methods("POST")
	r.HandleFunc("/rest/storage/errors/reset", b.mw.FailIfNotActivated(b.mw.AdminSecuredHandle(b.StorageErrorsReset))).Methods("POST")
	r.HandleFunc("/rest/event/trigger", b.mw.FailIfNotActivated(b.mw.AdminSecuredHandle(b.EventTrigger))).Methods("POST")
	r.HandleFunc("/rest/deactivate", b.mw.FailIfNotActivated(b.mw.AdminSecuredHandle(b.Deactivate))).Methods("POST")
	r.HandleFunc("/rest/certificate", b.mw.FailIfNotActivated(b.mw.AdminSecuredHandle(b.certificate.Certificate))).Methods("GET")
	r.HandleFunc("/rest/certificate/log", b.mw.FailIfNotActivated(b.mw.AdminSecuredHandle(b.certificate.CertificateLog))).Methods("GET")
	r.HandleFunc("/rest/access", b.mw.FailIfNotActivated(b.mw.AdminSecuredHandle(b.GetAccess))).Methods("GET")
	r.HandleFunc("/rest/access", b.mw.FailIfNotActivated(b.mw.AdminSecuredHandle(b.SetAccess))).Methods("POST")
	r.HandleFunc("/rest/mail_relay", b.mw.FailIfNotActivated(b.mw.AdminSecuredHandle(b.GetMailRelay))).Methods("GET")
	r.HandleFunc("/rest/mail_relay", b.mw.FailIfNotActivated(b.mw.AdminSecuredHandle(b.SetMailRelay))).Methods("POST")
	r.HandleFunc("/rest/default_app", b.mw.FailIfNotActivated(b.mw.AdminSecuredHandle(b.defaultApp.Get))).Methods("GET")
	r.HandleFunc("/rest/default_app", b.mw.FailIfNotActivated(b.mw.AdminSecuredHandle(b.defaultApp.Set))).Methods("POST")
	r.HandleFunc("/rest/apps/available", b.mw.FailIfNotActivated(b.mw.AdminSecuredHandle(b.AppsAvailable))).Methods("GET")
	r.HandleFunc("/rest/apps/installed", b.mw.FailIfNotActivated(b.mw.SecuredHandle(b.AppsInstalled))).Methods("GET")
	r.HandleFunc("/rest/app/install", b.mw.FailIfNotActivated(b.mw.AdminSecuredHandle(b.AppInstall))).Methods("POST")
	r.HandleFunc("/rest/app/remove", b.mw.FailIfNotActivated(b.mw.AdminSecuredHandle(b.AppRemove))).Methods("POST")
	r.HandleFunc("/rest/app/upgrade", b.mw.FailIfNotActivated(b.mw.AdminSecuredHandle(b.AppUpgrade))).Methods("POST")
	r.HandleFunc("/rest/app", b.mw.FailIfNotActivated(b.mw.SecuredHandle(b.App))).Methods("GET")
	r.HandleFunc("/rest/logs", b.mw.FailIfNotActivated(b.mw.AdminSecuredHandle(b.Logs))).Methods("GET")
	r.HandleFunc("/rest/logs/send", b.mw.FailIfNotActivated(b.mw.AdminSecuredHandle(b.SendLogs))).Methods("POST")
	r.HandleFunc("/rest/device/url", b.mw.FailIfNotActivated(b.mw.AdminSecuredHandle(b.DeviceUrl))).Methods("GET")
	r.HandleFunc("/rest/restart", b.mw.FailIfNotActivated(b.mw.AdminSecuredHandle(b.Restart))).Methods("POST")
	r.HandleFunc("/rest/shutdown", b.mw.FailIfNotActivated(b.mw.AdminSecuredHandle(b.Shutdown))).Methods("POST")
	r.HandleFunc("/rest/uptime", b.mw.FailIfNotActivated(b.mw.SecuredHandle(b.Uptime))).Methods("GET")
	r.HandleFunc("/rest/network/interfaces", b.mw.FailIfNotActivated(b.mw.AdminSecuredHandle(b.NetworkInterfaces))).Methods("GET")
	r.PathPrefix("/rest/proxy/image").HandlerFunc(b.mw.FailIfNotActivated(b.mw.Secured(b.proxy.ProxyImageFunc())))
	r.HandleFunc("/rest/proxy_custom/list", b.mw.FailIfNotActivated(b.mw.AdminSecuredHandle(b.customProxy.List))).Methods("GET")
	r.HandleFunc("/rest/proxy_custom/add", b.mw.FailIfNotActivated(b.mw.AdminSecuredHandle(b.customProxy.Add))).Methods("POST")
	r.HandleFunc("/rest/proxy_custom/remove", b.mw.FailIfNotActivated(b.mw.AdminSecuredHandle(b.customProxy.Remove))).Methods("POST")

	r.NotFoundHandler = http.HandlerFunc(b.mw.NotFoundHandler)

	r.Use(b.mw.JsonHeader)

	b.logger.Info("Started backend")
	_ = http.Serve(listener, r)
	return nil
}

func (b *Backend) BackupList(_ *http.Request) (interface{}, error) {
	return b.backup.List()
}

func (b *Backend) GetBackupAuto(_ *http.Request) (interface{}, error) {
	return b.backup.Auto(), nil
}

func (b *Backend) SetBackupAuto(req *http.Request) (interface{}, error) {
	var request backup.Auto
	err := json.NewDecoder(req.Body).Decode(&request)
	if err != nil {
		fmt.Printf("parse error: %v\n", err.Error())
		return nil, errors.New("bad request")
	}
	err = b.backup.SetAuto(request)
	if err != nil {
		return nil, err
	}
	return "OK", nil
}

func (b *Backend) BackupRemove(req *http.Request) (interface{}, error) {
	var request model.BackupRemoveRequest
	err := json.NewDecoder(req.Body).Decode(&request)
	if err != nil {
		fmt.Printf("parse error: %v\n", err.Error())
		return nil, errors.New("file is missing")
	}
	err = b.backup.Remove(request.File)
	if err != nil {
		return nil, err
	}
	return "removed", nil
}

func (b *Backend) BackupCreate(req *http.Request) (interface{}, error) {
	var request model.BackupCreateRequest
	err := json.NewDecoder(req.Body).Decode(&request)
	if err != nil {
		fmt.Printf("parse error: %v\n", err.Error())
		return nil, errors.New("app is missing")
	}
	err = b.JobMaster.Offer("backup.create", func() error { return b.backup.Create(request.App) })
	return "submitted", err
}

func (b *Backend) BackupRestore(req *http.Request) (interface{}, error) {
	var request model.BackupRestoreRequest
	err := json.NewDecoder(req.Body).Decode(&request)
	if err != nil {
		fmt.Printf("parse error: %v\n", err.Error())
		return nil, errors.New("file is missing")
	}
	err = b.JobMaster.Offer("backup.restore", func() error { return b.backup.Restore(request.File) })
	return "submitted", err
}

func (b *Backend) SystemUpgrade(_ *http.Request) (interface{}, error) {
	return "submitted", b.systemUpgrade.Request()
}

func (b *Backend) SystemUpgradeProgress(_ *http.Request) (interface{}, error) {
	return b.systemUpgrade.Progress()
}

func (b *Backend) InstallerUpgrade(_ *http.Request) (interface{}, error) {
	err := b.updateGuard.Idle()
	if err != nil {
		return nil, err
	}
	info, err := b.snapd.Installer()
	if err != nil {
		return nil, err
	}
	version := info.StoreVersion
	err = b.JobMaster.Offer("installer.upgrade", func() error { return b.snapdUpgrader.Upgrade(version) })
	return "submitted", err
}

func (b *Backend) JobStatus(_ *http.Request) (interface{}, error) {
	return b.JobMaster.Status(), nil
}

func (b *Backend) EventTrigger(req *http.Request) (interface{}, error) {
	var request model.EventTriggerRequest
	err := json.NewDecoder(req.Body).Decode(&request)
	if err != nil {
		fmt.Printf("parse error: %v\n", err.Error())
		return nil, errors.New("event is missing")
	}
	return "ok", b.eventTrigger.RunEventOnAllApps(request.Event)
}

func (b *Backend) RedirectInfo(_ *http.Request) (interface{}, error) {
	fmt.Printf("redirect info\n")
	response := &model.RedirectInfoResponse{
		Domain: b.redirectConfig.Domain(),
	}
	return response, nil
}

func (b *Backend) OIDCLogin(w http.ResponseWriter, req *http.Request) {
	deviceUrl := b.userConfig.DeviceUrl()
	canonical, err := url.Parse(deviceUrl)
	if err == nil && canonical.Host != "" && req.Host != canonical.Host {
		b.logger.Info("redirecting sign in to the device address",
			zap.String("from", req.Host), zap.String("to", canonical.Host))
		http.Redirect(w, req, deviceUrl+"/rest/oidc/login", http.StatusFound)
		return
	}

	authURL, state, codeVerifier, err := b.oidc.GetAuthorizationURL()
	if err != nil {
		b.mw.Fail(w, model.BadRequest(err))
		return
	}
	err = b.cookies.SetOIDCState(w, req, state, codeVerifier)
	if err != nil {
		b.mw.Fail(w, model.BadRequest(err))
		return
	}
	http.Redirect(w, req, authURL, http.StatusFound)
}

func (b *Backend) OIDCCallback(w http.ResponseWriter, req *http.Request) {
	query := req.URL.Query()

	if oidcError := query.Get("error"); oidcError != "" {
		description := query.Get("error_description")
		b.logger.Warn("OIDC authorization error", zap.String("error", oidcError), zap.String("description", description))
		http.Redirect(w, req, "/login?error=signin", http.StatusFound)
		return
	}

	code := query.Get("code")
	state := query.Get("state")

	if code == "" || state == "" {
		b.logger.Warn("OIDC callback missing code or state")
		http.Redirect(w, req, "/login?error=signin", http.StatusFound)
		return
	}

	savedState, codeVerifier, err := b.cookies.GetOIDCState(req)
	if err != nil {
		b.logger.Warn("OIDC callback without a session", zap.Error(err))
		http.Redirect(w, req, "/login?error=session", http.StatusFound)
		return
	}

	if state != savedState {
		b.mw.Fail(w, model.BadRequest(fmt.Errorf("invalid state")))
		return
	}

	username, err := b.oidc.ExchangeCode(code, codeVerifier)
	if err != nil {
		b.mw.Fail(w, model.BadRequest(err))
		return
	}

	err = b.cookies.ClearOIDCState(w, req)
	if err != nil {
		b.logger.Warn("unable to clear OIDC state", zap.Error(err))
	}

	err = b.cookies.ClearSessionUser(w, req)
	if err != nil {
		b.mw.Fail(w, model.BadRequest(err))
		return
	}
	err = b.cookies.SetSessionUser(w, req, username)
	if err != nil {
		b.mw.Fail(w, model.BadRequest(err))
		return
	}
	http.Redirect(w, req, "/", http.StatusFound)
}

const loginTokenFile = "/var/snap/platform/common/login-token"

func (b *Backend) LoginToken(w http.ResponseWriter, req *http.Request) {
	var request struct {
		Token string `json:"token"`
	}
	err := json.NewDecoder(req.Body).Decode(&request)
	if err != nil || request.Token == "" {
		b.mw.Fail(w, model.BadRequest(fmt.Errorf("missing token")))
		return
	}

	data, err := os.ReadFile(loginTokenFile)
	if err != nil {
		b.mw.Fail(w, model.BadRequest(fmt.Errorf("no pending login token")))
		return
	}

	parts := strings.SplitN(string(data), ":", 2)
	if len(parts) != 2 {
		_ = os.Remove(loginTokenFile)
		b.mw.Fail(w, model.BadRequest(fmt.Errorf("invalid token file")))
		return
	}

	savedToken := parts[0]
	username := parts[1]

	if request.Token != savedToken {
		b.mw.Fail(w, model.BadRequest(fmt.Errorf("invalid token")))
		return
	}

	_ = os.Remove(loginTokenFile)

	err = b.cookies.SetSessionUser(w, req, username)
	if err != nil {
		b.mw.Fail(w, model.BadRequest(err))
		return
	}

	response := model.Response{Success: true}
	responseJson, err := json.Marshal(response)
	if err != nil {
		b.mw.Fail(w, model.BadRequest(err))
		return
	}
	_, _ = fmt.Fprint(w, string(responseJson))
}

func (b *Backend) GetAccess(_ *http.Request) (interface{}, error) {
	response := &model.Access{
		RelayEnabled: b.userConfig.IsRelayEnabled(),
		Ipv4:         b.userConfig.GetPublicIp(),
		Ipv4Enabled:  b.userConfig.IsIpv4Enabled(),
		Ipv4Public:   b.userConfig.IsIpv4Public(),
		AccessPort:   b.userConfig.GetPublicPort(),
		Ipv6Enabled:  b.userConfig.IsIpv6Enabled(),
	}
	return response, nil
}

func (b *Backend) IsActivated(_ *http.Request) (interface{}, error) {
	activated := b.userConfig.IsActivated()
	response := &model.ActivationStatusResponse{Activated: activated}
	if activated {
		response.DeviceUrl = b.userConfig.DeviceUrl()
	}
	return response, nil
}

func (b *Backend) GetMailRelay(_ *http.Request) (interface{}, error) {
	return &model.MailRelay{Enabled: b.userConfig.IsMailRelayEnabled()}, nil
}

func (b *Backend) SetMailRelay(req *http.Request) (interface{}, error) {
	var request model.MailRelay
	if err := json.NewDecoder(req.Body).Decode(&request); err != nil {
		return nil, errors.New("mail relay request is wrong")
	}
	if err := b.userConfig.SetMailRelayEnabled(request.Enabled); err != nil {
		return nil, err
	}
	if err := b.externalAddress.Sync(); err != nil {
		return nil, err
	}
	if err := b.eventTrigger.RunMailRelayChangeEvent(); err != nil {
		return nil, err
	}
	return request, nil
}

func (b *Backend) SetAccess(req *http.Request) (interface{}, error) {
	var request model.Access
	err := json.NewDecoder(req.Body).Decode(&request)
	if err != nil {
		fmt.Printf("parse error: %v\n", err.Error())
		return nil, errors.New("access request is wrong")
	}

	warning, err := b.externalAddress.Update(request)
	if err != nil {
		return nil, err
	}
	return model.AccessResponse{Access: request, Warning: warning}, nil
}

func (b *Backend) AppsAvailable(_ *http.Request) (interface{}, error) {
	return b.snapd.StoreUserApps()
}

func (b *Backend) AppsInstalled(_ *http.Request) (interface{}, error) {
	return b.snapd.InstalledUserApps()
}

func (b *Backend) AppUpgrade(req *http.Request) (interface{}, error) {
	var request model.AppActionRequest
	err := json.NewDecoder(req.Body).Decode(&request)
	if err != nil {
		fmt.Printf("parse error: %v\n", err.Error())
		return nil, errors.New("wrong request")
	}
	if request.AppId == update.PlatformApp {
		err = b.updateGuard.Idle()
	} else {
		err = b.updateGuard.SnapdUsable()
	}
	if err != nil {
		return nil, err
	}
	return nil, b.snapd.Upgrade(request.AppId)
}

func (b *Backend) AppInstall(req *http.Request) (interface{}, error) {
	var request model.AppActionRequest
	err := json.NewDecoder(req.Body).Decode(&request)
	if err != nil {
		fmt.Printf("parse error: %v\n", err.Error())
		return nil, errors.New("wrong request")
	}
	err = b.updateGuard.SnapdUsable()
	if err != nil {
		return nil, err
	}
	return nil, b.snapd.Install(request.AppId)
}

func (b *Backend) AppRemove(req *http.Request) (interface{}, error) {
	var request model.AppActionRequest
	err := json.NewDecoder(req.Body).Decode(&request)
	if err != nil {
		fmt.Printf("parse error: %v\n", err.Error())
		return nil, errors.New("wrong request")
	}

	return nil, b.snapd.Remove(request.AppId)
}

func (b *Backend) App(req *http.Request) (interface{}, error) {
	query := req.URL.Query()
	if query.Has("app_id") {
		id := query.Get("app_id")
		return b.snapd.Find(id)
	} else {
		return nil, errors.New("app_id query param is missing")
	}
}

func (b *Backend) InstallerVersion(_ *http.Request) (interface{}, error) {
	return b.snapd.Installer()
}

func (b *Backend) OsStatus(_ *http.Request) (interface{}, error) {
	status, err := b.osUpgrader.Status()
	if err != nil {
		return nil, err
	}
	status.Allowed = b.systemUpgrade.OsTarget(status) != ""
	return status, nil
}

func (b *Backend) InstallerStatus(_ *http.Request) (interface{}, error) {
	return b.changesClient.Changes()
}

func (b *Backend) Id(_ *http.Request) (interface{}, error) {
	id, err := b.identification.Id()
	if err != nil {
		fmt.Printf("parse error: %v\n", err.Error())
		return nil, errors.New("id is not available")
	}
	return id, nil
}

func (b *Backend) Deactivate(_ *http.Request) (interface{}, error) {
	if err := b.userConfig.SetDeactivated(); err != nil {
		return nil, err
	}
	return "OK", nil
}

func (b *Backend) StorageBootExtend(_ *http.Request) (interface{}, error) {
	_ = b.JobMaster.Offer("storage.boot.extend", func() error { return b.storage.BootExtend() })
	return "submitted", nil
}

func (b *Backend) StorageDisks(_ *http.Request) (interface{}, error) {
	return b.disks.AvailableDisks()
}

func (b *Backend) StorageBootDisk(_ *http.Request) (interface{}, error) {
	return b.disks.RootPartition()
}

func (b *Backend) StorageDiskDeactivate(_ *http.Request) (interface{}, error) {
	return "OK", b.disks.Deactivate()
}

func (b *Backend) StorageActivatePartition(req *http.Request) (interface{}, error) {
	var request model.StorageActivatePartitionRequest
	err := json.NewDecoder(req.Body).Decode(&request)
	if err != nil {
		fmt.Printf("parse error: %v\n", err.Error())
		return nil, err
	}
	if request.Format {
		err = b.storage.Format(request.Device)
		if err != nil {
			fmt.Printf("format error: %v\n", err.Error())
			return nil, err
		}
	}

	return "OK", b.JobMaster.Offer("storage.activate.partition", func() error { return b.disks.ActivatePartition(request.Device) })

}

func (b *Backend) StorageActivateDisks(req *http.Request) (interface{}, error) {
	var request model.StorageActivateDisksRequest
	err := json.NewDecoder(req.Body).Decode(&request)
	if err != nil {
		fmt.Printf("parse error: %v\n", err.Error())
		return nil, err
	}

	return "OK", b.JobMaster.Offer("storage.activate.disks", func() error { return b.disks.ActivateDisks(request.Devices, request.Format) })
}

func (b *Backend) StorageSpace(_ *http.Request) (interface{}, error) {
	return b.diskSpace.Status(), nil
}

func (b *Backend) StorageHealth(_ *http.Request) (interface{}, error) {
	return b.storageHealth.Get()
}

func (b *Backend) StorageCheck(_ *http.Request) (interface{}, error) {
	return "OK", b.storageChecks.Start()
}

func (b *Backend) StorageCheckSmart(req *http.Request) (interface{}, error) {
	var request model.StorageSmartTestRequest
	err := json.NewDecoder(req.Body).Decode(&request)
	if err != nil {
		return nil, err
	}
	return "OK", b.storageChecks.StartSmartTest(request.Device)
}

func (b *Backend) StorageCheckSchedule(_ *http.Request) (interface{}, error) {
	return b.storageChecks.Schedule(), nil
}

func (b *Backend) StorageCheckScheduleSave(req *http.Request) (interface{}, error) {
	var schedule storagemodel.CheckSchedule
	err := json.NewDecoder(req.Body).Decode(&schedule)
	if err != nil {
		return nil, err
	}
	err = b.storageChecks.SetSchedule(schedule)
	if err != nil {
		return nil, err
	}
	return b.storageChecks.Schedule(), nil
}

func (b *Backend) StorageAlerts(_ *http.Request) (interface{}, error) {
	return b.storageAlerts.Get()
}

func (b *Backend) StorageAlertsSeen(_ *http.Request) (interface{}, error) {
	return "OK", b.storageAlerts.Seen()
}

func (b *Backend) StorageErrorsReset(_ *http.Request) (interface{}, error) {
	return "OK", b.storageChecks.ResetErrors()
}

func (b *Backend) StorageLastError(_ *http.Request) (interface{}, error) {
	return "OK", b.disks.GetLastError()
}

func (b *Backend) StorageClearError(_ *http.Request) (interface{}, error) {
	b.disks.ClearLastError()
	return "OK", nil
}

func (b *Backend) Logs(_ *http.Request) (interface{}, error) {
	return b.journalCtl.ReadAll(func(line string) bool {
		return true
	}), nil
}

func (b *Backend) DeviceUrl(_ *http.Request) (interface{}, error) {
	return b.userConfig.DeviceUrl(), nil
}

func (b *Backend) Restart(_ *http.Request) (interface{}, error) {
	b.power.Restart()
	return "OK", nil
}

func (b *Backend) Shutdown(_ *http.Request) (interface{}, error) {
	b.power.Shutdown()
	return "OK", nil
}

func (b *Backend) Uptime(_ *http.Request) (interface{}, error) {
	return b.uptime.Seconds()
}

func (b *Backend) NetworkInterfaces(_ *http.Request) (interface{}, error) {
	return b.iface.List()
}

func (b *Backend) SendLogs(req *http.Request) (interface{}, error) {
	includeSupport := false
	query := req.URL.Query()
	if query.Has("include_support") {
		includeSupport = query.Get("include_support") == "true"
	}
	return b.support.Send(includeSupport), nil
}

func (b *Backend) User(req *http.Request) (interface{}, error) {
	username, _ := b.cookies.GetSessionUser(req)
	isAdmin, err := b.userManager.IsAdmin(username)
	if err != nil {
		b.logger.Warn("unable to check admin status", zap.Error(err))
	}
	return &model.UserInfo{
		Admin:    isAdmin,
		Username: username,
	}, nil
}

func (b *Backend) UserLogout(w http.ResponseWriter, req *http.Request) {
	err := b.cookies.ClearSessionUser(w, req)
	if err != nil {
		b.mw.Fail(w, &model.ServiceError{InternalError: err, StatusCode: http.StatusBadRequest})
		return
	}
	autheliaLogout := fmt.Sprintf("%s/logout", b.userConfig.Url("auth"))
	http.Redirect(w, req, autheliaLogout, http.StatusFound)
}

func (b *Backend) Users(_ *http.Request) (interface{}, error) {
	return b.userManager.ListUsers()
}

func (b *Backend) UserAdd(req *http.Request) (interface{}, error) {
	var request UserAddRequest
	if err := json.NewDecoder(req.Body).Decode(&request); err != nil {
		return nil, errors.New("wrong request")
	}
	return "ok", b.userManager.AddUser(request.Username, request.Password, request.Email, request.Admin)
}

func (b *Backend) UserRemove(req *http.Request) (interface{}, error) {
	var request UserRemoveRequest
	if err := json.NewDecoder(req.Body).Decode(&request); err != nil {
		return nil, errors.New("wrong request")
	}
	return "ok", b.userManager.RemoveUser(request.Username)
}

func (b *Backend) UserSetEmail(req *http.Request) (interface{}, error) {
	var request UserSetEmailRequest
	if err := json.NewDecoder(req.Body).Decode(&request); err != nil {
		return nil, errors.New("wrong request")
	}
	return "ok", b.userManager.SetUserEmail(request.Username, request.Email)
}

func (b *Backend) UserSetPassword(req *http.Request) (interface{}, error) {
	var request UserSetPasswordRequest
	if err := json.NewDecoder(req.Body).Decode(&request); err != nil {
		return nil, errors.New("wrong request")
	}
	return "ok", b.userManager.SetPassword(request.Username, request.Password)
}

func (b *Backend) UserSetAdmin(req *http.Request) (interface{}, error) {
	var request UserSetAdminRequest
	if err := json.NewDecoder(req.Body).Decode(&request); err != nil {
		return nil, errors.New("wrong request")
	}
	return "ok", b.userManager.SetAdmin(request.Username, request.Admin)
}

func (b *Backend) UserPasskeys(req *http.Request) (interface{}, error) {
	username := req.URL.Query().Get("username")
	if username == "" {
		return nil, errors.New("username is required")
	}
	return b.passkeys.List(username)
}

func (b *Backend) UserPasskeyRemove(req *http.Request) (interface{}, error) {
	var request UserPasskeyRemoveRequest
	if err := json.NewDecoder(req.Body).Decode(&request); err != nil {
		return nil, errors.New("wrong request")
	}
	return "ok", b.passkeys.Remove(request.Username, request.ID)
}

func (b *Backend) UserPasskeysReset(req *http.Request) (interface{}, error) {
	var request UserPasskeysResetRequest
	if err := json.NewDecoder(req.Body).Decode(&request); err != nil {
		return nil, errors.New("wrong request")
	}
	return "ok", b.passkeys.Reset(request.Username)
}

func (b *Backend) Passkeys(req *http.Request) (interface{}, error) {
	username, err := b.cookies.GetSessionUser(req)
	if err != nil {
		return nil, err
	}
	return b.passkeys.List(username)
}

func (b *Backend) PasskeyRemove(req *http.Request) (interface{}, error) {
	username, err := b.cookies.GetSessionUser(req)
	if err != nil {
		return nil, err
	}
	var request PasskeyRemoveRequest
	if err := json.NewDecoder(req.Body).Decode(&request); err != nil {
		return nil, errors.New("wrong request")
	}
	return "ok", b.passkeys.Remove(username, request.ID)
}

func (b *Backend) PasskeysReset(req *http.Request) (interface{}, error) {
	username, err := b.cookies.GetSessionUser(req)
	if err != nil {
		return nil, err
	}
	return "ok", b.passkeys.Reset(username)
}

func (b *Backend) Groups(_ *http.Request) (interface{}, error) {
	return b.groupManager.ListGroups()
}

func (b *Backend) GroupAdd(req *http.Request) (interface{}, error) {
	var request GroupAddRequest
	if err := json.NewDecoder(req.Body).Decode(&request); err != nil {
		return nil, errors.New("wrong request")
	}
	return "ok", b.groupManager.AddGroup(request.Name)
}

func (b *Backend) GroupRemove(req *http.Request) (interface{}, error) {
	var request GroupRemoveRequest
	if err := json.NewDecoder(req.Body).Decode(&request); err != nil {
		return nil, errors.New("wrong request")
	}
	return "ok", b.groupManager.RemoveGroup(request.Name)
}

func (b *Backend) GroupMemberAdd(req *http.Request) (interface{}, error) {
	var request GroupMemberRequest
	if err := json.NewDecoder(req.Body).Decode(&request); err != nil {
		return nil, errors.New("wrong request")
	}
	return "ok", b.groupManager.AddGroupMember(request.Group, request.Username)
}

func (b *Backend) GroupMemberRemove(req *http.Request) (interface{}, error) {
	var request GroupMemberRequest
	if err := json.NewDecoder(req.Body).Decode(&request); err != nil {
		return nil, errors.New("wrong request")
	}
	return "ok", b.groupManager.RemoveGroupMember(request.Group, request.Username)
}

func (b *Backend) HealthEvents(req *http.Request) (interface{}, error) {
	limit := 100
	if v := req.URL.Query().Get("limit"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 && n <= 1000 {
			limit = n
		}
	}
	return b.health.Events(limit)
}

func (b *Backend) HealthMetrics(_ *http.Request) (interface{}, error) {
	return b.health.Metrics()
}

func (b *Backend) GetTwoFactorSettings(_ *http.Request) (interface{}, error) {
	return map[string]interface{}{
		"enabled":      b.userConfig.IsTwoFactorEnabled(),
		"authelia_url": b.userConfig.Url("auth"),
	}, nil
}

func (b *Backend) SetTwoFactorSettings(req *http.Request) (interface{}, error) {
	var request struct {
		Enabled bool `json:"enabled"`
	}
	err := json.NewDecoder(req.Body).Decode(&request)
	if err != nil {
		return nil, errors.New("bad request")
	}
	err = b.userConfig.SetTwoFactorEnabled(request.Enabled)
	if err != nil {
		return nil, err
	}
	_ = b.totp.ResetAll()
	err = b.authelia.InitConfig()
	if err != nil {
		return nil, fmt.Errorf("unable to apply 2FA settings: %w", err)
	}
	err = b.authelia.WaitForReady()
	if err != nil {
		return nil, fmt.Errorf("authelia not ready after 2FA settings change: %w", err)
	}
	return "OK", nil
}

func (b *Backend) GetTimezone(_ *http.Request) (interface{}, error) {
	return map[string]interface{}{
		"timezone": b.timezone.Current(),
	}, nil
}

func (b *Backend) SetTimezone(req *http.Request) (interface{}, error) {
	var request struct {
		Timezone string `json:"timezone"`
	}
	err := json.NewDecoder(req.Body).Decode(&request)
	if err != nil {
		return nil, errors.New("bad request")
	}
	if err := b.timezone.Apply(request.Timezone); err != nil {
		return nil, err
	}
	return "OK", nil
}

func (b *Backend) GetTime(_ *http.Request) (interface{}, error) {
	tz := b.timezone.Current()
	loc, err := time.LoadLocation(tz)
	if err != nil {
		loc = time.UTC
	}
	return map[string]interface{}{
		"timezone": tz,
		"time":     time.Now().In(loc).Format(time.RFC3339),
	}, nil
}

func (b *Backend) GenerateTOTP(req *http.Request) (interface{}, error) {
	username, err := b.cookies.GetSessionUser(req)
	if err != nil {
		return nil, fmt.Errorf("unable to get session user: %w", err)
	}
	b.logger.Info("generating TOTP", zap.String("username", username))
	uri, err := b.totp.Generate(username)
	if err != nil {
		return nil, fmt.Errorf("unable to generate TOTP: %w", err)
	}
	return map[string]interface{}{
		"uri": uri,
	}, nil
}
