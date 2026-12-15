package redirect

import (
	"encoding/json"
	"fmt"
	"github.com/syncloud/platform/config"
	"github.com/syncloud/platform/distro"
	"github.com/syncloud/platform/http"
	"github.com/syncloud/platform/identification"
	"github.com/syncloud/platform/network"
	"github.com/syncloud/platform/version"
	"go.uber.org/zap"
	"io"
	"log"
	"sync/atomic"
)

type UserConfig interface {
	GetDomainUpdateToken() *string
	GetDkimKey() *string
	IsMailRelayEnabled() bool
}

type RedirectConfig interface {
	ApiUrl() string
	UserUpdateToken() (string, error)
}

type ReleaseSource interface {
	Read() (*distro.Release, error)
}

type KernelSource interface {
	Read() (string, error)
}

type OsUpgradeReportSource interface {
	Get() string
}

type Service struct {
	userConfig      UserConfig
	redirect        RedirectConfig
	idParser        identification.IdParser
	netInfo         network.Interfaces
	client          http.Client
	version         version.Version
	release         ReleaseSource
	kernel          KernelSource
	osUpgradeReport OsUpgradeReportSource
	osUpgradeTarget atomic.Value
	logger          *zap.Logger
}

func New(userConfig UserConfig, redirect RedirectConfig, idParser identification.IdParser, netInfo network.Interfaces, client http.Client, version version.Version, release ReleaseSource, kernel KernelSource, osUpgradeReport OsUpgradeReportSource, logger *zap.Logger) *Service {
	return &Service{
		userConfig:      userConfig,
		redirect:        redirect,
		idParser:        idParser,
		netInfo:         netInfo,
		client:          client,
		version:         version,
		release:         release,
		kernel:          kernel,
		osUpgradeReport: osUpgradeReport,
		logger:          logger,
	}
}

func (r *Service) Authenticate(email string, password string) (*User, error) {
	request := &UserCredentials{Email: email, Password: password}
	url := fmt.Sprintf("%s/user", r.redirect.ApiUrl())
	body, err := r.postAndCheck(url, request)
	if err != nil {
		return nil, err
	}
	var redirectUserResponse UserResponse
	err = json.Unmarshal(*body, &redirectUserResponse)
	if err != nil {
		return nil, err
	}
	return &redirectUserResponse.Data, nil
}

func (r *Service) CertbotPresent(token, fqdn string, value ...string) error {
	request := &CertbotPresentRequest{Token: token, Fqdn: fqdn, Values: value}
	url := fmt.Sprintf("%s/certbot/present", r.redirect.ApiUrl())
	r.logger.Info(fmt.Sprintf("dns present: %s", url))
	_, err := r.postAndCheck(url, request)
	return err
}

func (r *Service) CertbotCleanUp(token, fqdn string) error {
	request := &CertbotCleanUpRequest{Token: token, Fqdn: fqdn}
	url := fmt.Sprintf("%s/certbot/cleanup", r.redirect.ApiUrl())
	r.logger.Info(fmt.Sprintf("dns cleanup: %s", url))
	_, err := r.postAndCheck(url, request)
	return err
}

func (r *Service) SendLogs(logs string, includeSupport bool) error {
	url := fmt.Sprintf("%s/%s", r.redirect.ApiUrl(), "user/log_v2")
	token, err := r.redirect.UserUpdateToken()
	if err != nil {
		return err
	}
	request := SendLogsRequest{
		Token:          token,
		Data:           logs,
		IncludeSupport: includeSupport,
	}
	_, err = r.postAndCheck(url, request)
	return err
}

func (r *Service) Acquire(email string, password string, domain string) (*Domain, error) {

	deviceId, err := r.idParser.Id()
	if err != nil {
		return nil, err
	}

	request := &FreeDomainAcquireRequest{
		Email:            email,
		Password:         password,
		Domain:           domain,
		DeviceMacAddress: deviceId.MacAddress,
		DeviceName:       deviceId.Name,
		DeviceTitle:      deviceId.Title}
	url := fmt.Sprintf("%s/%s", r.redirect.ApiUrl(), "domain/acquire_v2")

	body, err := r.postAndCheck(url, request)
	if err != nil {
		return nil, err
	}
	var response FreeDomainAcquireResponse
	err = json.Unmarshal(*body, &response)
	if err != nil {
		return nil, err
	}
	if !response.Success {
		return nil, fmt.Errorf("failed to acquire domain")
	}
	return response.Data, nil
}

func (r *Service) Reset() error {
	return r.Update(false, nil, nil, true, false, true)
}

func (r *Service) Update(relay bool, ipv4 *string, port *int, ipv4Enabled bool, ipv4Public bool, ipv6Enabled bool) error {

	platformVersion, err := r.version.Get()
	if err != nil {
		return err
	}
	release, err := r.release.Read()
	if err != nil {
		return err
	}
	kernel, err := r.kernel.Read()
	if err != nil {
		return err
	}
	updateToken := r.userConfig.GetDomainUpdateToken()
	if updateToken == nil {
		return fmt.Errorf("domain update token is not evailable")
	}

	request := &FreeDomainUpdateRequest{
		Token:           *updateToken,
		PlatformVersion: platformVersion,
		Os:              release.Codename,
		Kernel:          kernel,
		WebProtocol:     config.WebProtocol,
		WebPort:         port,
		WebLocalPort:    config.WebAccessPort,
		Relay:           relay,
		MailRelay:       r.userConfig.IsMailRelayEnabled(),
		Ipv4Enabled:     ipv4Enabled,
		Ipv6Enabled:     ipv6Enabled,
	}

	if ipv4Enabled {
		localIpAddr, err := r.netInfo.LocalIPv4()
		if err != nil {
			return err
		}
		localIp := localIpAddr.String()
		request.LocalIp = &localIp

		if ipv4Public {
			if ipv4 == nil {
				ipv4, err = r.netInfo.PublicIPv4()
				if err != nil {
					return err
				}
				log.Printf("public ipv4: %s", *ipv4)
			}
			request.Ip = ipv4
		}
		request.MapLocalAddress = !ipv4Public
	}

	if ipv6Enabled {
		ipv6, _ := r.netInfo.IPv6()
		request.Ipv6 = ipv6
	}

	osUpgradeStatus := r.osUpgradeReport.Get()
	if osUpgradeStatus != "" {
		request.OsUpgradeStatus = &osUpgradeStatus
	}

	dkimKey := r.userConfig.GetDkimKey()
	if dkimKey != nil {
		request.DkimKey = dkimKey
	}

	url := fmt.Sprintf("%s/%s", r.redirect.ApiUrl(), "domain/update")
	body, err := r.postAndCheck(url, request)
	if err != nil {
		return err
	}
	var response DomainUpdateResponse
	err = json.Unmarshal(*body, &response)
	if err != nil {
		return err
	}
	target := ""
	if response.Data != nil && response.Data.OsUpgradeTarget != nil {
		target = *response.Data.OsUpgradeTarget
	}
	r.osUpgradeTarget.Store(target)
	return nil
}

func (r *Service) OsUpgradeTarget() string {
	target, _ := r.osUpgradeTarget.Load().(string)
	return target
}

func (r *Service) postAndCheck(url string, request interface{}) (*[]byte, error) {
	requestJson, err := json.Marshal(request)
	if err != nil {
		return nil, err
	}
	resp, err := r.client.Post(url, "application/json", requestJson)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}
	err = CheckHttpError(resp.StatusCode, body)
	if err != nil {
		return nil, err
	}
	return &body, nil
}

func CheckHttpError(status int, body []byte) error {
	if status == 200 {
		return nil
	}
	var redirectResponse Response
	err := json.Unmarshal(body, &redirectResponse)
	bodyString := string(body)
	if err != nil {
		log.Printf("error parsing redirect response: %v\n", err)
		return &PassThroughJsonError{
			Message: "Unable to parse Redirect response",
			Json:    bodyString,
		}
	}
	log.Printf("http error: %s\n", bodyString)
	return &PassThroughJsonError{
		Message: redirectResponse.Message,
		Json:    bodyString,
	}
}
