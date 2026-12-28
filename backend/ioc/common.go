package ioc

import (
	"github.com/golobby/container/v3"
	"github.com/hashicorp/go-retryablehttp"
	"github.com/syncloud/platform/access"
	"github.com/syncloud/platform/activation"
	"github.com/syncloud/platform/auth"
	"github.com/syncloud/platform/backup"
	"github.com/syncloud/platform/ca"
	"github.com/syncloud/platform/caddy"
	"github.com/syncloud/platform/cert"
	"github.com/syncloud/platform/cli"
	"github.com/syncloud/platform/config"
	"github.com/syncloud/platform/connection"
	"github.com/syncloud/platform/cron"
	"github.com/syncloud/platform/date"
	"github.com/syncloud/platform/distro"
	"github.com/syncloud/platform/du"
	"github.com/syncloud/platform/event"
	"github.com/syncloud/platform/hardware/lcd"
	"github.com/syncloud/platform/health"
	"github.com/syncloud/platform/hook"
	"github.com/syncloud/platform/identification"
	"github.com/syncloud/platform/job"
	"github.com/syncloud/platform/log"
	"github.com/syncloud/platform/network"
	"github.com/syncloud/platform/redirect"
	"github.com/syncloud/platform/rest"
	"github.com/syncloud/platform/session"
	"github.com/syncloud/platform/snap"
	"github.com/syncloud/platform/stability"
	"github.com/syncloud/platform/storage"
	"github.com/syncloud/platform/storage/btrfs"
	"github.com/syncloud/platform/storage/kernel"
	"github.com/syncloud/platform/storage/smart"
	"github.com/syncloud/platform/support"
	"github.com/syncloud/platform/systemd"
	"github.com/syncloud/platform/timezone"
	"github.com/syncloud/platform/update"
	"github.com/syncloud/platform/version"
	"go.uber.org/zap"
	"path"
	"time"
)

const (
	CertificateLogger = "CertificateLogger"
)

var logger = log.Default()

func Init(userConfig string, systemConfig string, backupDir string, varDir string) (container.Container, error) {
	c := container.New()
	err := c.Singleton(func() *config.Db {
		return config.NewDb(userConfig, logger)
	})
	if err != nil {
		return nil, err
	}
	err = c.Singleton(func(db *config.Db) (*config.Migrator, error) {
		migrator := config.NewMigrator(db)
		if err := migrator.Migrate(); err != nil {
			return nil, err
		}
		return migrator, nil
	})
	if err != nil {
		return nil, err
	}
	err = c.Singleton(func(db *config.Db, _ *config.Migrator) *config.Redirect {
		return config.NewRedirect(db)
	})
	if err != nil {
		return nil, err
	}
	err = c.Singleton(func(db *config.Db, _ *config.Migrator) *config.UserConfig {
		return config.NewUserConfig(db, logger)
	})
	if err != nil {
		return nil, err
	}
	err = c.Singleton(func(db *config.Db, _ *config.Migrator) *config.OIDC {
		return config.NewOIDC(db)
	})
	if err != nil {
		return nil, err
	}
	err = c.Singleton(func(db *config.Db, _ *config.Migrator) *config.CustomProxy {
		return config.NewCustomProxy(db)
	})
	if err != nil {
		return nil, err
	}
	err = c.Singleton(func() *config.SystemConfig {
		systemConfig := config.NewSystemConfig(systemConfig)
		systemConfig.Load()
		return systemConfig
	})
	if err != nil {
		return nil, err
	}
	err = c.Singleton(func() *zap.Logger { return logger })
	if err != nil {
		return nil, err
	}
	err = c.NamedSingleton(CertificateLogger, func() *zap.Logger {
		return logger.With(zap.String(log.CategoryKey, log.CategoryCertificate))
	})
	if err != nil {
		return nil, err
	}
	err = c.Singleton(func() *network.TcpInterfaces { return network.New() })
	if err != nil {
		return nil, err
	}
	err = c.Singleton(func() *retryablehttp.Client {
		retryClient := retryablehttp.NewClient()
		retryClient.RetryMax = 10
		return retryClient
	})
	if err != nil {
		return nil, err
	}
	err = c.Singleton(func() *version.PlatformVersion { return version.New() })
	if err != nil {
		return nil, err
	}
	err = c.Singleton(func() *distro.ReleaseReader { return distro.NewReleaseReader(distro.OsReleaseFile) })
	if err != nil {
		return nil, err
	}
	err = c.Singleton(func() *distro.KernelReader { return distro.NewKernelReader(distro.KernelReleaseFile) })
	if err != nil {
		return nil, err
	}
	err = c.Singleton(func() *distro.UpgradeReport { return distro.NewUpgradeReport() })
	if err != nil {
		return nil, err
	}
	err = c.Singleton(func() *identification.Parser { return identification.New() })
	if err != nil {
		return nil, err
	}
	err = c.Singleton(func(logger *zap.Logger) *cli.ShellExecutor { return cli.New(logger) })
	if err != nil {
		return nil, err
	}
	err = c.Singleton(func(logger *zap.Logger) *auth.SystemPasswordChanger { return auth.NewSystemPassword(logger) })

	if err != nil {
		return nil, err
	}
	err = c.Singleton(func(executor *cli.ShellExecutor, logger *zap.Logger) *snap.Cli { return snap.NewCli(executor, logger) })
	if err != nil {
		return nil, err
	}
	err = c.Singleton(func(executor *cli.ShellExecutor, systemConfig *config.SystemConfig) *systemd.Control {
		return systemd.New(executor, systemConfig, logger)
	})
	if err != nil {
		return nil, err
	}
	err = c.Singleton(func(systemConfig *config.SystemConfig, userConfig *config.UserConfig, customProxy *config.CustomProxy, control *systemd.Control) *caddy.Caddy {
		return caddy.New(control, systemConfig, userConfig, caddy.NewProxyConfigAdapter(customProxy))
	})
	if err != nil {
		return nil, err
	}

	err = c.Singleton(func(
		userConfig *config.UserConfig,
		redirectConfig *config.Redirect,
		identification *identification.Parser,
		iface *network.TcpInterfaces,
		client *retryablehttp.Client,
		version *version.PlatformVersion,
		release *distro.ReleaseReader,
		kernel *distro.KernelReader,
		osUpgradeReport *distro.UpgradeReport,
	) (*redirect.Service, error) {
		var certLogger *zap.Logger
		err := c.NamedResolve(&certLogger, CertificateLogger)
		if err != nil {
			return nil, err
		}
		return redirect.New(
			userConfig,
			redirectConfig,
			identification,
			iface,
			client,
			version,
			release,
			kernel,
			osUpgradeReport,
			logger,
		), nil
	})
	if err != nil {
		return nil, err
	}
	err = c.Singleton(func() *date.RealProvider { return date.New() })
	if err != nil {
		return nil, err
	}
	err = c.Singleton(func(redirectService *redirect.Service, userConfig *config.UserConfig, redirectConfig *config.Redirect, systemConfig *config.SystemConfig) (*cert.Certbot, error) {
		var certLogger *zap.Logger
		err := c.NamedResolve(&certLogger, CertificateLogger)
		if err != nil {
			return nil, err
		}
		return cert.NewCertbot(redirectService, userConfig, redirectConfig, systemConfig, certLogger), nil
	})
	if err != nil {
		return nil, err
	}
	err = c.Singleton(func(systemConfig *config.SystemConfig, userConfig *config.UserConfig, provider *date.RealProvider) (*cert.Fake, error) {
		var certLogger *zap.Logger
		err := c.NamedResolve(&certLogger, CertificateLogger)
		if err != nil {
			return nil, err
		}
		return cert.NewFake(systemConfig, userConfig, provider, cert.SubjectOrganization, cert.DefaultDuration, certLogger), nil
	})
	if err != nil {
		return nil, err
	}
	err = c.Singleton(func() *snap.SnapdHttpClient { return snap.NewSnapdHttpClient(logger) })
	if err != nil {
		return nil, err
	}

	err = c.Singleton(func(snapClient *snap.SnapdHttpClient) *snap.ChangesClient {
		return snap.NewChangesClient(snapClient, logger)
	})
	if err != nil {
		return nil, err
	}
	err = c.Singleton(func(executor *cli.ShellExecutor) *update.UnitState {
		return update.NewUnitState(executor)
	})
	if err != nil {
		return nil, err
	}
	err = c.Singleton(func(changesClient *snap.ChangesClient, units *update.UnitState) *update.Guard {
		return update.NewGuard(changesClient, units)
	})
	if err != nil {
		return nil, err
	}

	err = c.Singleton(func(
		snapClient *snap.SnapdHttpClient,
		systemConfig *config.SystemConfig,
		client *retryablehttp.Client,
		userConfig *config.UserConfig,
	) *snap.Server {
		return snap.NewServer(
			snapClient,
			systemConfig,
			userConfig,
			client,
			logger,
		)
	})

	if err != nil {
		return nil, err
	}
	err = c.Singleton(func(snapServer *snap.Server, snapCli *snap.Cli, logger *zap.Logger) *event.Trigger {
		return event.New(snapServer, snapCli, logger)
	})
	if err != nil {
		return nil, err
	}
	err = c.Singleton(func(trigger *event.Trigger, logger *zap.Logger) *event.AccessChangeRunner {
		return event.NewAccessChangeRunner(trigger, logger)
	})
	if err != nil {
		return nil, err
	}
	err = c.Singleton(func(systemConfig *config.SystemConfig, userConfig *config.UserConfig, provider *date.RealProvider, certbot *cert.Certbot, fakeCert *cert.Fake, caddyService *caddy.Caddy, eventTrigger *event.Trigger) (*cert.CertificateGenerator, error) {
		var certLogger *zap.Logger
		err := c.NamedResolve(&certLogger, CertificateLogger)
		if err != nil {
			return nil, err
		}
		return cert.New(systemConfig, userConfig, provider, certbot, fakeCert, caddyService, eventTrigger, certLogger), nil
	})
	if err != nil {
		return nil, err
	}
	err = c.Singleton(func(certGenerator *cert.CertificateGenerator) *cron.CertificateJob {
		return cron.NewCertificateJob(certGenerator)
	})
	if err != nil {
		return nil, err
	}

	err = c.Singleton(func(userConfig *config.UserConfig, redirectConfig *config.Redirect, redirectService *redirect.Service, eventTrigger *event.Trigger, client *retryablehttp.Client, netInfo *network.TcpInterfaces, logger *zap.Logger) *access.PortProbe {
		return access.NewProbe(userConfig, redirectConfig, client, logger)
	})

	if err != nil {
		return nil, err
	}
	err = c.Singleton(func(control *systemd.Control, systemConfig *config.SystemConfig, userConfig *config.UserConfig, redirectConfig *config.Redirect) *access.RelayClient {
		return access.NewRelayClient(control, systemConfig, userConfig, redirectConfig, access.NewFrpcAdminClient(systemConfig.DataDir()), logger)
	})
	if err != nil {
		return nil, err
	}
	err = c.Singleton(func(probe *access.PortProbe, userConfig *config.UserConfig, redirectService *redirect.Service, relayClient *access.RelayClient, accessChange *event.AccessChangeRunner, caddyService *caddy.Caddy, netInfo *network.TcpInterfaces, logger *zap.Logger) *access.ExternalAddress {
		return access.New(probe, userConfig, redirectService, relayClient, accessChange, caddyService, netInfo, logger)
	})
	if err != nil {
		return nil, err
	}
	err = c.Singleton(func() *job.SingleJobMaster { return job.NewMaster() })
	if err != nil {
		return nil, err
	}
	err = c.Singleton(func(master *job.SingleJobMaster, logger *zap.Logger) *job.Worker {
		return job.NewWorker(master, logger)
	})
	if err != nil {
		return nil, err
	}
	err = c.Singleton(func(executor *cli.ShellExecutor) *du.ShellDiskUsage {
		return du.New(executor)
	})
	if err != nil {
		return nil, err
	}
	err = c.Singleton(func(executor *cli.ShellExecutor, diskusage *du.ShellDiskUsage, snapCli *snap.Cli, snapServer *snap.Server, logger *zap.Logger, userConfig *config.UserConfig, dateProvider *date.RealProvider) *backup.Backup {
		return backup.New(backupDir, varDir, executor, diskusage, snapCli, snapServer, userConfig, dateProvider, logger)
	})
	if err != nil {
		return nil, err
	}
	err = c.Singleton(func(job *access.ExternalAddress) *cron.ExternalAddressJob {
		return cron.NewExternalAddressJob(job)
	})
	if err != nil {
		return nil, err
	}
	err = c.Singleton(func() *cron.SimpleScheduler { return &cron.SimpleScheduler{} })

	if err != nil {
		return nil, err
	}
	err = c.Singleton(func(snapd *snap.Server, userConfig *config.UserConfig, provider *date.RealProvider, backup *backup.Backup, scheduler *cron.SimpleScheduler, logger *zap.Logger) *cron.BackupJob {
		return cron.NewBackupJob(snapd, userConfig, backup, provider, scheduler, logger)
	})
	if err != nil {
		return nil, err
	}
	err = c.Singleton(func(dateProvider *date.RealProvider) *cron.TimeSyncJob {
		return cron.NewTimeSyncJob(cron.NewNtpTimeSource(5*time.Second), cron.NewSystemClock(), cron.TimeSyncServers, dateProvider, logger)
	})
	if err != nil {
		return nil, err
	}
	err = c.Singleton(func(timeSync *cron.TimeSyncJob) *cron.StartupTimeSync {
		return cron.NewStartupTimeSync(timeSync, time.Minute, 5*time.Second, logger)
	})
	if err != nil {
		return nil, err
	}
	err = c.Singleton(func(snapd *snap.Server, client *retryablehttp.Client) *snap.Snapd {
		return snap.NewSnapd(snapd, client.StandardClient(), logger)
	})
	if err != nil {
		return nil, err
	}
	err = c.Singleton(func(snapd *snap.Server, upgrader *snap.Snapd, master *job.SingleJobMaster, guard *update.Guard, scheduler *cron.SimpleScheduler, provider *date.RealProvider) *cron.SnapdUpgradeJob {
		return cron.NewSnapdUpgradeJob(snapd, upgrader, master, guard, scheduler, provider, logger)
	})
	if err != nil {
		return nil, err
	}
	err = c.Singleton(func(release *distro.ReleaseReader, executor *cli.ShellExecutor) *distro.Upgrader {
		return distro.NewUpgrader(release, executor, distro.UpgradeBinary, distro.UpgradeWorkDir, logger)
	})
	if err != nil {
		return nil, err
	}
	err = c.Singleton(func() *distro.Disk { return distro.NewDisk() })
	if err != nil {
		return nil, err
	}
	err = c.Singleton(func(upgrader *distro.Upgrader, disk *distro.Disk, redirectService *redirect.Service, snapd *snap.Server, guard *update.Guard, scheduler *cron.SimpleScheduler, provider *date.RealProvider, osUpgradeReport *distro.UpgradeReport) *cron.OsUpgradeJob {
		return cron.NewOsUpgradeJob(upgrader, disk, redirectService, snapd, guard, scheduler, provider, osUpgradeReport, logger)
	})
	if err != nil {
		return nil, err
	}
	err = c.Singleton(func(snapd *snap.Server, snapdUpgrader *snap.Snapd, osUpgrader *distro.Upgrader, redirectService *redirect.Service, guard *update.Guard) *update.System {
		return update.NewSystem(snapd, snapdUpgrader, osUpgrader, redirectService, guard, update.PlanFile, logger)
	})
	if err != nil {
		return nil, err
	}
	err = c.Singleton(func(client *snap.SnapdHttpClient) *snap.Snapshots {
		return snap.NewSnapshots(client, logger)
	})
	if err != nil {
		return nil, err
	}
	err = c.Singleton(func(snapshots *snap.Snapshots) *cron.SnapshotsJob {
		return cron.NewSnapshotsJob(snapshots, logger)
	})
	if err != nil {
		return nil, err
	}
	err = c.Singleton(func(systemConfig *config.SystemConfig, executor *cli.ShellExecutor, logger *zap.Logger) *storage.Storage {
		return storage.New(systemConfig, executor, logger)
	})
	if err != nil {
		return nil, err
	}
	err = c.Singleton(func() *auth.LdapClient { return auth.NewLdapClient() })
	if err != nil {
		return nil, err
	}
	err = c.Singleton(func() *auth.UsernameValidator { return auth.NewUsernameValidator() })
	if err != nil {
		return nil, err
	}
	err = c.Singleton(func() *auth.PasswordValidator { return auth.NewPasswordValidator() })
	if err != nil {
		return nil, err
	}
	err = c.Singleton(func() *auth.PasswordHasher { return auth.NewPasswordHasher() })
	if err != nil {
		return nil, err
	}
	err = c.Singleton(func(userConfig *config.UserConfig) *auth.EmailResolver { return auth.NewEmailResolver(userConfig) })
	if err != nil {
		return nil, err
	}
	err = c.Singleton(func(passwordHasher *auth.PasswordHasher) *auth.UserBuilder {
		return auth.NewUserBuilder(passwordHasher)
	})
	if err != nil {
		return nil, err
	}
	err = c.Singleton(func(ldapClient *auth.LdapClient) *auth.GroupManager {
		return auth.NewGroupManager(ldapClient)
	})
	if err != nil {
		return nil, err
	}
	err = c.Singleton(func(ldapClient *auth.LdapClient, groups *auth.GroupManager, usernameValidator *auth.UsernameValidator, passwordValidator *auth.PasswordValidator, passwordHasher *auth.PasswordHasher, emailResolver *auth.EmailResolver, userBuilder *auth.UserBuilder) *auth.UserManager {
		return auth.NewUserManager(ldapClient, groups, usernameValidator, passwordValidator, passwordHasher, emailResolver, userBuilder)
	})
	if err != nil {
		return nil, err
	}
	err = c.Singleton(func(snapService *snap.Cli, systemConfig *config.SystemConfig, executor *cli.ShellExecutor, ldapClient *auth.LdapClient, passwordChanger *auth.SystemPasswordChanger, passwordHasher *auth.PasswordHasher) *auth.Initializer {
		return auth.NewInitializer(snapService, systemConfig.DataDir(), systemConfig.AppDir(), systemConfig.ConfigDir(), executor, ldapClient, passwordChanger, passwordHasher)
	})
	if err != nil {
		return nil, err
	}
	err = c.Singleton(func(ldapClient *auth.LdapClient) *auth.Authenticator {
		return auth.NewAuthenticator(ldapClient, logger)
	})

	if err != nil {
		return nil, err
	}
	err = c.Singleton(func(userConfig *config.UserConfig) *session.Cookies {
		return session.New(userConfig, logger)
	})
	if err != nil {
		return nil, err
	}

	err = c.Singleton(func(executor *cli.ShellExecutor) *auth.SecretGenerator {
		return auth.NewSecretGenerator(executor)
	})
	if err != nil {
		return nil, err
	}

	err = c.Singleton(func(userConfig *config.UserConfig, systemConfig *config.SystemConfig) *auth.OIDCService {
		return auth.NewOIDCService(userConfig, path.Join(systemConfig.DataDir(), "authelia.socket"), logger)
	})
	if err != nil {
		return nil, err
	}

	err = c.Singleton(func(systemConfig *config.SystemConfig) *auth.AutheliaHealth {
		return auth.NewAutheliaHealth(path.Join(systemConfig.DataDir(), "authelia.socket"), logger)
	})
	if err != nil {
		return nil, err
	}

	err = c.Singleton(func(executor *cli.ShellExecutor) *auth.TOTP {
		return auth.NewTOTP(executor, hook.DataDir, logger)
	})
	if err != nil {
		return nil, err
	}

	err = c.Singleton(func() *auth.Passkeys {
		return auth.NewPasskeys(hook.DataDir)
	})
	if err != nil {
		return nil, err
	}

	err = c.Singleton(func(
		userConfig *config.UserConfig,
		oidc *config.OIDC,
		systemd *systemd.Control,
		secretGenerator *auth.SecretGenerator,
		executor *cli.ShellExecutor,
		health *auth.AutheliaHealth,
	) *auth.Authelia {
		return auth.NewAuthelia(
			path.Join(hook.AppDir, "config/authelia"),
			path.Join(hook.DataDir, "config/authelia"),
			hook.DataDir,
			path.Join(hook.DataDir, "authelia.socket"),
			userConfig,
			oidc,
			systemd,
			secretGenerator,
			executor,
			health,
			logger,
		)
	})
	if err != nil {
		return nil, err
	}

	err = c.Singleton(func(ldapService *auth.Initializer, caddyService *caddy.Caddy, userConfig *config.UserConfig,
		eventTrigger *event.Trigger, cookies *session.Cookies,
		storage *storage.Storage, web *auth.Authelia,
	) *activation.Device {
		return activation.NewDevice(
			userConfig,
			ldapService,
			caddyService,
			eventTrigger,
			cookies,
			storage,
			web,
		)
	})
	if err != nil {
		return nil, err
	}

	err = c.Singleton(func() connection.InternetChecker { return connection.NewInternetChecker() })
	if err != nil {
		return nil, err
	}
	err = c.Singleton(func(internetChecker connection.InternetChecker, userConfig *config.UserConfig, redirectConfig *config.Redirect,
		redirectService *redirect.Service, device *activation.Device, certGenerator *cert.CertificateGenerator,
		logger *zap.Logger,
	) *activation.Managed {
		return activation.NewManaged(internetChecker, userConfig, redirectConfig, redirectService, device, certGenerator, logger)
	})
	if err != nil {
		return nil, err
	}
	err = c.Singleton(func(internetChecker connection.InternetChecker, userConfig *config.UserConfig, redirectConfig *config.Redirect, device *activation.Device,
		certGenerator *cert.CertificateGenerator, logger *zap.Logger) *activation.Custom {
		return activation.NewCustom(internetChecker, userConfig, redirectConfig, device, certGenerator, logger)
	})
	if err != nil {
		return nil, err
	}
	err = c.Singleton(func(executor *cli.ShellExecutor, userConfig *config.UserConfig) *timezone.Applier {
		return timezone.NewApplier(executor, userConfig)
	})
	if err != nil {
		return nil, err
	}
	err = c.Singleton(func(activationManaged *activation.Managed, activationCustom *activation.Custom, tz *timezone.Applier) *rest.Activate {
		return rest.NewActivateBackend(activationManaged, activationCustom, tz)
	})
	if err != nil {
		return nil, err
	}
	err = c.Singleton(func(executor *cli.ShellExecutor) *systemd.Journal { return systemd.NewJournal(executor) })

	if err != nil {
		return nil, err
	}
	err = c.Singleton(func(certGenerator *cert.CertificateGenerator, journalCtl *systemd.Journal) *rest.Certificate {
		return rest.NewCertificate(certGenerator, journalCtl)
	})

	if err != nil {
		return nil, err
	}
	err = c.Singleton(func(config *config.SystemConfig) *storage.PathChecker { return storage.NewPathChecker(config, logger) })
	if err != nil {
		return nil, err
	}
	err = c.Singleton(func(systemConfig *config.SystemConfig, executor *cli.ShellExecutor, checker *storage.PathChecker) *storage.Lsblk {
		return storage.NewLsblk(systemConfig, checker, executor, logger)
	})
	if err != nil {
		return nil, err
	}
	err = c.Singleton(func(executor *cli.ShellExecutor) *storage.FreeSpaceChecker {
		return storage.NewFreeSpaceChecker(executor)
	})
	if err != nil {
		return nil, err
	}
	err = c.Singleton(func() *storage.FileSystemStat { return storage.NewFileSystemStat() })
	if err != nil {
		return nil, err
	}
	err = c.Singleton(func(fileSystem *storage.FileSystemStat, systemConfig *config.SystemConfig) *storage.DiskSpace {
		return storage.NewDiskSpace(fileSystem, systemConfig, logger)
	})
	if err != nil {
		return nil, err
	}
	err = c.Singleton(func() *storage.Linker { return storage.NewLinker(logger) })
	if err != nil {
		return nil, err
	}
	err = c.Singleton(func(systemConfig *config.SystemConfig, executor *cli.ShellExecutor) *btrfs.Stats {
		return btrfs.NewStats(systemConfig, executor)
	})
	if err != nil {
		return nil, err
	}
	err = c.Singleton(func(executor *cli.ShellExecutor) *btrfs.ModuleLoader { return btrfs.NewModuleLoader(executor) })
	if err != nil {
		return nil, err
	}
	err = c.Singleton(func(systemConfig *config.SystemConfig, executor *cli.ShellExecutor, stats *btrfs.Stats, systemd *systemd.Control, modules *btrfs.ModuleLoader) *btrfs.Disks {
		return btrfs.NewDisks(systemConfig, executor, systemd, modules, logger)
	})
	if err != nil {
		return nil, err
	}
	err = c.Singleton(func(systemConfig *config.SystemConfig, freeSpaceChecker *storage.FreeSpaceChecker,
		systemd *systemd.Control, eventTrigger *event.Trigger, lsblk *storage.Lsblk,
		executor *cli.ShellExecutor, linker *storage.Linker, btrfs *btrfs.Disks, stats *btrfs.Stats) *storage.Disks {
		return storage.NewDisks(systemConfig, eventTrigger, lsblk, systemd, freeSpaceChecker, linker, executor, btrfs, stats, logger)
	})

	if err != nil {
		return nil, err
	}
	err = c.Singleton(func(executor *cli.ShellExecutor) *smart.Smartctl { return smart.NewSmartctl(executor, logger) })
	if err != nil {
		return nil, err
	}
	err = c.Singleton(func(executor *cli.ShellExecutor) *kernel.Log { return kernel.NewLog(executor) })
	if err != nil {
		return nil, err
	}
	err = c.Singleton(func() *kernel.PortResolver { return kernel.NewPortResolver("/sys") })
	if err != nil {
		return nil, err
	}
	err = c.Singleton(func(systemConfig *config.SystemConfig, executor *cli.ShellExecutor) *btrfs.Scrub {
		return btrfs.NewScrub(systemConfig, executor)
	})
	if err != nil {
		return nil, err
	}
	err = c.Singleton(func(changesClient *snap.ChangesClient, master *job.SingleJobMaster) *storage.RefreshGuard {
		return storage.NewRefreshGuard(changesClient, master)
	})
	if err != nil {
		return nil, err
	}
	err = c.Singleton(func(lsblk *storage.Lsblk, smartctl *smart.Smartctl, kernelLog *kernel.Log, ports *kernel.PortResolver, scrub *btrfs.Scrub, stats *btrfs.Stats, userConfig *config.UserConfig, guard *storage.RefreshGuard) *storage.Health {
		return storage.NewHealth(lsblk, smartctl, kernelLog, ports, scrub, stats, userConfig, guard, logger)
	})
	if err != nil {
		return nil, err
	}
	err = c.Singleton(func(lsblk *storage.Lsblk, smartctl *smart.Smartctl, scrub *btrfs.Scrub, stats *btrfs.Stats, userConfig *config.UserConfig, kernelLog *kernel.Log, guard *storage.RefreshGuard) *storage.Checks {
		return storage.NewChecks(lsblk, smartctl, scrub, stats, userConfig, kernelLog, guard, logger)
	})
	if err != nil {
		return nil, err
	}
	err = c.Singleton(func(health *storage.Health, disks *storage.Disks, userConfig *config.UserConfig) *storage.Alerts {
		return storage.NewAlerts(health, disks, userConfig)
	})
	if err != nil {
		return nil, err
	}
	err = c.Singleton(func(checks *storage.Checks, userConfig *config.UserConfig, provider *date.RealProvider) *cron.StorageCheckJob {
		return cron.NewStorageCheckJob(checks, userConfig, provider, logger)
	})
	if err != nil {
		return nil, err
	}
	err = c.Singleton(func(job1 *cron.CertificateJob, job2 *cron.ExternalAddressJob, job3 *cron.BackupJob, job4 *cron.TimeSyncJob, job5 *cron.SnapdUpgradeJob, job6 *cron.SnapshotsJob, job7 *cron.StorageCheckJob, job8 *cron.OsUpgradeJob, userConfig *config.UserConfig) *cron.Cron {
		return cron.New([]cron.Job{job1, job2, job3, job4, job5, job6, job7, job8}, time.Minute*5, userConfig)
	})
	if err != nil {
		return nil, err
	}
	err = c.Singleton(func() *support.LogAggregator {
		return support.NewAggregator(logger)
	})

	if err != nil {
		return nil, err
	}
	err = c.Singleton(func(aggregator *support.LogAggregator, redirectService *redirect.Service) *support.Sender {
		return support.NewSender(aggregator, redirectService)
	})

	if err != nil {
		return nil, err
	}
	err = c.Singleton(func(redirect *config.Redirect, snapServer *snap.Server) *rest.Proxy {
		return rest.NewProxy(redirect, snapServer)
	})

	if err != nil {
		return nil, err
	}
	err = c.Singleton(func(customProxy *config.CustomProxy, caddyService *caddy.Caddy) *rest.CustomProxy {
		return rest.NewCustomProxy(customProxy, caddyService)
	})

	if err != nil {
		return nil, err
	}
	err = c.Singleton(func(userConfig *config.UserConfig, snapServer *snap.Server, caddyService *caddy.Caddy, authelia *auth.Authelia) *rest.DefaultApp {
		return rest.NewDefaultApp(userConfig, snapServer, caddyService, authelia)
	})

	if err != nil {
		return nil, err
	}
	err = c.Singleton(func(cookies *session.Cookies, userManager *auth.UserManager, userConfig *config.UserConfig) *rest.Middleware {
		return rest.NewMiddleware(cookies, userManager, userConfig, logger)
	})
	if err != nil {
		return nil, err
	}

	err = c.Singleton(func(executor *cli.ShellExecutor) *ca.Store {
		return ca.NewStore(path.Join(hook.AppDir, "certs"), "/usr/share/ca-certificates/mozilla", "/etc/ca-certificates.conf", executor, logger)
	})
	if err != nil {
		return nil, err
	}

	err = c.Singleton(func(
		checker *storage.PathChecker,
		linker *storage.Linker,
		systemConfig *config.SystemConfig,
		userConfig *config.UserConfig,
		certGenerator *cert.CertificateGenerator,
		ldapService *auth.Initializer,
		caddyService *caddy.Caddy,
		web *auth.Authelia,
		systemdControl *systemd.Control,
		caStore *ca.Store,
	) *hook.Install {
		return hook.NewInstall(
			checker,
			linker,
			systemConfig,
			certGenerator,
			ldapService,
			caddyService,
			web,
			systemdControl,
			caStore,
			logger,
		)
	})
	if err != nil {
		return nil, err
	}

	err = c.Singleton(func() *lcd.Display {
		return lcd.NewDisplay()
	})
	if err != nil {
		return nil, err
	}

	err = c.Singleton(func(systemConfig *config.SystemConfig) *stability.EventLog {
		return stability.NewEventLog(path.Join(systemConfig.DataDir(), "stability-events.jsonl"))
	})
	if err != nil {
		return nil, err
	}
	err = c.Singleton(func() *health.Collector {
		return health.NewCollector("/proc")
	})
	if err != nil {
		return nil, err
	}
	err = c.Singleton(func(events *stability.EventLog, collector *health.Collector) *health.Health {
		return health.NewHealth(events, collector)
	})
	if err != nil {
		return nil, err
	}

	return c, nil
}
