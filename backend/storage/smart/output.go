package smart

import (
	"fmt"
	"github.com/syncloud/platform/storage/model"
)

const (
	AttributeReallocated          = 5
	AttributePending              = 197
	AttributeOfflineUncorrectable = 198
	AttributeCrcErrors            = 199
	NotAvailable                  = "SMART is not available for this disk"
	SelfTestNotSupported          = "this disk does not support self-tests"
	SelfTestRunning               = "a self-test is already running"
	LogEntries                    = 5
)

type Output struct {
	Smartctl        Info               `json:"smartctl"`
	SmartStatus     *Status            `json:"smart_status"`
	AtaSmartData    *AtaSmartData      `json:"ata_smart_data"`
	Attributes      *AtaAttributes     `json:"ata_smart_attributes"`
	PowerOnTime     *PowerOnTime       `json:"power_on_time"`
	Temperature     *Temperature       `json:"temperature"`
	SelfTestLog     *SelfTestLog       `json:"ata_smart_self_test_log"`
	NvmeSelfTestLog *NvmeSelfTestLog   `json:"nvme_self_test_log"`
	NvmeHealth      *NvmeHealthLog     `json:"nvme_smart_health_information_log"`
	NvmeCommands    *NvmeAdminCommands `json:"nvme_optional_admin_commands"`
}

func (o *Output) Supported() bool {
	return o.SmartStatus != nil
}

func (o *Output) SelfTestSupported() bool {
	if o.AtaSmartData != nil && o.AtaSmartData.Capabilities != nil && o.AtaSmartData.Capabilities.SelfTestsSupported {
		return true
	}
	return o.NvmeCommands != nil && o.NvmeCommands.SelfTest
}

func (o *Output) Failure() string {
	for _, message := range o.Smartctl.Messages {
		if message.Severity == "error" {
			return message.String
		}
	}
	return fmt.Sprintf("smartctl failed with exit status %d", o.Smartctl.ExitStatus)
}

func (o *Output) Succeeded() bool {
	return o.Smartctl.ExitStatus&0x7 == 0
}

func (o *Output) Message() string {
	for _, message := range o.Smartctl.Messages {
		if message.Severity == "error" {
			return message.String
		}
	}
	return NotAvailable
}

func (o *Output) Health() model.SmartHealth {
	passed := o.SmartStatus.Passed
	health := model.SmartHealth{
		Available:            true,
		SelfTestSupported:    o.SelfTestSupported(),
		Passed:               &passed,
		Reallocated:          o.Attributes.Raw(AttributeReallocated),
		Pending:              o.Attributes.Raw(AttributePending),
		OfflineUncorrectable: o.Attributes.Raw(AttributeOfflineUncorrectable),
		CrcErrors:            o.Attributes.Raw(AttributeCrcErrors),
	}
	if o.PowerOnTime != nil {
		hours := o.PowerOnTime.Hours
		health.PowerOnHours = &hours
	}
	if o.Temperature != nil {
		current := o.Temperature.Current
		health.Temperature = &current
	}
	if o.NvmeHealth != nil {
		mediaErrors := o.NvmeHealth.MediaErrors
		spare := o.NvmeHealth.AvailableSpare
		used := o.NvmeHealth.PercentageUsed
		health.MediaErrors = &mediaErrors
		health.AvailableSpare = &spare
		health.PercentageUsed = &used
	}
	health.SelfTest = o.selfTest()
	health.Log = o.log()
	return health
}

func (o *Output) log() []model.SmartLogEntry {
	entries := []model.SmartLogEntry{}
	if o.SelfTestLog != nil {
		for _, entry := range o.SelfTestLog.Standard.Table {
			entries = append(entries, model.SmartLogEntry{
				Type:   entry.Type.String,
				Status: entry.Status.String,
				Passed: entry.Status.Passed,
				Hours:  entry.LifetimeHours,
			})
		}
	}
	if o.NvmeSelfTestLog != nil {
		for _, entry := range o.NvmeSelfTestLog.Table {
			entries = append(entries, model.SmartLogEntry{
				Type:   entry.Code.String,
				Status: entry.Result.String,
				Passed: entry.Passed(),
				Hours:  entry.PowerOnHours,
			})
		}
	}
	if len(entries) > LogEntries {
		entries = entries[:LogEntries]
	}
	return entries
}

func (o *Output) selfTest() model.SmartTestResult {
	result := model.SmartTestResult{}
	if o.AtaSmartData != nil && o.AtaSmartData.SelfTest != nil {
		status := o.AtaSmartData.SelfTest.Status
		if status.RemainingPercent != nil {
			result.Running = true
			result.RemainingPercent = *status.RemainingPercent
		} else {
			result.LastStatus = status.String
			result.LastPassed = status.Passed
		}
	}
	if o.SelfTestLog != nil && len(o.SelfTestLog.Standard.Table) > 0 {
		last := o.SelfTestLog.Standard.Table[0]
		hours := last.LifetimeHours
		result.LastType = last.Type.String
		result.LastStatus = last.Status.String
		result.LastPassed = last.Status.Passed
		result.LastHours = &hours
	}
	if o.NvmeSelfTestLog != nil {
		if o.NvmeSelfTestLog.Running() {
			result.Running = true
			result.RemainingPercent = 100 - o.NvmeSelfTestLog.CompletionPercent
		}
		if len(o.NvmeSelfTestLog.Table) > 0 {
			last := o.NvmeSelfTestLog.Table[0]
			hours := last.PowerOnHours
			result.LastType = last.Code.String
			result.LastStatus = last.Result.String
			result.LastPassed = last.Passed()
			result.LastHours = &hours
		}
	}
	return result
}
