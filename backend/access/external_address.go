package access

import (
	"fmt"
	"github.com/syncloud/platform/config"
	"github.com/syncloud/platform/rest/model"
	"go.uber.org/zap"
	"net"
)

const (
	CodeIpv4NotDetected  = "ipv4NotDetected"
	CodeIpv4NotReachable = "ipv4NotReachable"
	CodeIpv6NotAvailable = "ipv6NotAvailable"
	CodeIpv6NotReachable = "ipv6NotReachable"
)

type UserConfig interface {
	IsRedirectEnabled() bool
	SetIpv4Enabled(enabled bool) error
	SetIpv4Public(enabled bool) error
	SetIpv6Enabled(enabled bool) error
	SetRelayEnabled(enabled bool) error
	SetPublicIp(publicIp *string) error
	SetPublicPort(port *int) error
	GetPublicIp() *string
	GetPublicPort() *int
	IsIpv6Enabled() bool
	IsIpv4Public() bool
	IsIpv4Enabled() bool
	IsRelayEnabled() bool
}

type Redirect interface {
	Update(relay bool, ipv4 *string, port *int, ipv4Enabled bool, ipv4Public bool, ipv6Enabled bool) error
}

type Relay interface {
	Apply(relayEnabled bool) error
}

type Trigger interface {
	Trigger()
}

type PublicProxy interface {
	InitConfig() error
	ReloadPublic() error
}

type NetworkInfo interface {
	IPv6() (*string, error)
	PublicIPv4() (*string, error)
}

type Response struct {
	Success bool    `json:"success"`
	Message *string `json:"message"`
}

type Probe interface {
	Probe(ip string, port int) error
}

type ExternalAddress struct {
	probe      Probe
	userConfig UserConfig
	redirect   Redirect
	relay      Relay
	trigger    Trigger
	proxy      PublicProxy
	network    NetworkInfo
	logger     *zap.Logger
}

func New(probe Probe, userConfig UserConfig, redirect Redirect, relay Relay, trigger Trigger, proxy PublicProxy, network NetworkInfo, logger *zap.Logger) *ExternalAddress {
	return &ExternalAddress{
		probe:      probe,
		userConfig: userConfig,
		redirect:   redirect,
		relay:      relay,
		trigger:    trigger,
		proxy:      proxy,
		network:    network,
		logger:     logger,
	}
}

func (a *ExternalAddress) Update(request model.Access) (*string, error) {

	a.logger.Info(fmt.Sprintf("update relay: %v, ipv4 enabled: %v, ipv4 public: %v, ipv6 enabled: %v",
		request.RelayEnabled, request.Ipv4Enabled, request.Ipv4Public, request.Ipv6Enabled))

	if request.AccessPort != nil && (*request.AccessPort < 1 || *request.AccessPort > 65535) {
		return nil, fmt.Errorf("access port %d is out of range 1-65535", *request.AccessPort)
	}

	if err := a.userConfig.SetRelayEnabled(request.RelayEnabled); err != nil {
		return nil, err
	}

	if err := a.relay.Apply(request.RelayEnabled); err != nil {
		return nil, err
	}

	ipv4 := request.Ipv4
	ipv4ToSave := ipv4
	if request.Ipv4Manual() {

		port := config.WebAccessPort
		if request.AccessPort != nil {
			port = *request.AccessPort
		}
		if ipv4 != nil {
			addr := net.ParseIP(*ipv4)
			if addr.To4() == nil {
				ipv4 = nil
				ipv4ToSave = nil
			}
		}

		if request.Ipv4Public {
			if ipv4 == nil {
				publicIp, err := a.network.PublicIPv4()
				if err != nil {
					return nil, model.Coded(CodeIpv4NotDetected, err)
				}
				ipv4 = publicIp
			}
			err := a.probe.Probe(*ipv4, port)
			if err != nil {
				return nil, model.Coded(CodeIpv4NotReachable, err)
			}
		}
	} else {
		ipv4 = nil
		ipv4ToSave = nil
	}

	var warning *string
	if request.Ipv6Enabled {
		ipv6, err := a.network.IPv6()
		if err != nil {
			return nil, model.Coded(CodeIpv6NotAvailable, err)
		}
		if ipv6 == nil {
			return nil, model.Coded(CodeIpv6NotAvailable, fmt.Errorf("no ipv6 address on this device"))
		}
		if err := a.probe.Probe(*ipv6, config.WebAccessPort); err != nil {
			a.logger.Info("ipv6 is not reachable from the internet", zap.Error(err))
			code := CodeIpv6NotReachable
			warning = &code
		}
	}

	if a.userConfig.IsRedirectEnabled() {
		err := a.redirect.Update(
			request.RelayEnabled,
			ipv4,
			request.AccessPort,
			request.Ipv4Active(),
			request.Ipv4PublicDirect(),
			request.Ipv6Enabled)
		if err != nil {
			return nil, err
		}
	}
	if err := a.userConfig.SetIpv4Enabled(request.Ipv4Enabled); err != nil {
		return nil, err
	}
	if err := a.userConfig.SetIpv4Public(request.Ipv4Public); err != nil {
		return nil, err
	}
	if err := a.userConfig.SetPublicIp(ipv4ToSave); err != nil {
		return nil, err
	}
	if err := a.userConfig.SetIpv6Enabled(request.Ipv6Enabled); err != nil {
		return nil, err
	}
	if err := a.userConfig.SetPublicPort(request.AccessPort); err != nil {
		return nil, err
	}

	if err := a.relay.Apply(request.RelayEnabled); err != nil {
		return nil, err
	}

	if err := a.proxy.InitConfig(); err != nil {
		return nil, err
	}
	if err := a.proxy.ReloadPublic(); err != nil {
		return nil, err
	}

	a.trigger.Trigger()
	return warning, nil

}

func (a *ExternalAddress) Sync() error {

	if a.userConfig.IsRedirectEnabled() {
		err := a.redirect.Update(
			a.userConfig.IsRelayEnabled(),
			a.userConfig.GetPublicIp(),
			a.userConfig.GetPublicPort(),
			a.userConfig.IsIpv4Enabled(),
			a.userConfig.IsIpv4Public(),
			a.userConfig.IsIpv6Enabled())
		if err != nil {
			return err
		}
	}
	return a.relay.Apply(a.userConfig.IsRelayEnabled())
}
