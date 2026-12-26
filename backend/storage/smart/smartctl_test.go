package smart

import (
	"github.com/stretchr/testify/assert"
	"github.com/syncloud/platform/log"
	"github.com/syncloud/platform/storage/model"
	"testing"
)

func TestHealth_AtaWithoutSelfTestLog(t *testing.T) {
	executor := &ExecutorStub{responses: map[string]string{"-j -a /dev/sda": "ata-no-self-test-log.json"}}
	health := NewSmartctl(executor, log.Default()).Health("/dev/sda")

	assert.True(t, health.Available)
	assert.True(t, *health.Passed)
	assert.Nil(t, health.Reallocated)
	assert.Nil(t, health.Pending)
	assert.Equal(t, int64(0), *health.CrcErrors)
	assert.Equal(t, int64(8784), *health.PowerOnHours)
	assert.Equal(t, int64(26), *health.Temperature)
	assert.Nil(t, health.MediaErrors)
	assert.False(t, health.SelfTest.Running)
	assert.Equal(t, "completed without error", health.SelfTest.LastStatus)
	assert.True(t, *health.SelfTest.LastPassed)
	assert.Equal(t, []string{"-j -a /dev/sda"}, executor.calls)
}

func TestHealth_SelfTestRunning(t *testing.T) {
	executor := &ExecutorStub{responses: map[string]string{"-j -a /dev/sdb": "ata-self-test-running.json"}}
	health := NewSmartctl(executor, log.Default()).Health("/dev/sdb")

	assert.True(t, health.Available)
	assert.Equal(t, int64(0), *health.Reallocated)
	assert.Equal(t, int64(0), *health.Pending)
	assert.Equal(t, int64(0), *health.OfflineUncorrectable)
	assert.Equal(t, int64(0), *health.CrcErrors)
	assert.True(t, health.SelfTest.Running)
	assert.Equal(t, 90, health.SelfTest.RemainingPercent)
}

func TestHealth_SelfTestDone(t *testing.T) {
	executor := &ExecutorStub{responses: map[string]string{"-j -a /dev/sdb": "ata-self-test-done.json"}}
	health := NewSmartctl(executor, log.Default()).Health("/dev/sdb")

	assert.False(t, health.SelfTest.Running)
	assert.Equal(t, "Short offline", health.SelfTest.LastType)
	assert.Equal(t, "Completed without error", health.SelfTest.LastStatus)
	assert.True(t, *health.SelfTest.LastPassed)
	assert.Equal(t, int64(213), *health.SelfTest.LastHours)
	passed := true
	assert.Equal(t, []model.SmartLogEntry{{Type: "Short offline", Status: "Completed without error", Passed: &passed, Hours: 213}}, health.Log)
}

func TestHealth_NotAvailable(t *testing.T) {
	executor := &ExecutorStub{responses: map[string]string{
		"-j -a /dev/loop0":        "unknown-device.json",
		"-j -d sat -a /dev/loop0": "unknown-device.json",
	}}
	health := NewSmartctl(executor, log.Default()).Health("/dev/loop0")

	assert.False(t, health.Available)
	assert.Equal(t, "/dev/loop0: Unable to detect device type", health.Message)
	assert.Nil(t, health.Passed)
	assert.Equal(t, []string{"-j -a /dev/loop0", "-j -d sat -a /dev/loop0"}, executor.calls)
}

func TestHealth_UsbBridgeNeedsSat(t *testing.T) {
	executor := &ExecutorStub{responses: map[string]string{
		"-j -a /dev/sdc":        "unknown-device.json",
		"-j -d sat -a /dev/sdc": "ata-self-test-done.json",
	}}
	health := NewSmartctl(executor, log.Default()).Health("/dev/sdc")

	assert.True(t, health.Available)
	assert.True(t, *health.Passed)
}

func TestHealth_SmartctlMissing(t *testing.T) {
	executor := &ExecutorStub{responses: map[string]string{}}
	health := NewSmartctl(executor, log.Default()).Health("/dev/sda")

	assert.False(t, health.Available)
	assert.Equal(t, "exit status 127", health.Message)
}

func TestStartShortTest_UsesDetectedDeviceType(t *testing.T) {
	executor := &ExecutorStub{responses: map[string]string{
		"-j -a /dev/sdc":              "unknown-device.json",
		"-j -d sat -a /dev/sdc":       "ata-self-test-done.json",
		"-j -d sat -t short /dev/sdc": "ata-self-test-done.json",
	}}
	err := NewSmartctl(executor, log.Default()).StartShortTest("/dev/sdc")

	assert.Nil(t, err)
	assert.Equal(t, "-j -d sat -t short /dev/sdc", executor.calls[2])
}

func TestStartShortTest_NotAvailable(t *testing.T) {
	executor := &ExecutorStub{responses: map[string]string{
		"-j -a /dev/loop0":        "unknown-device.json",
		"-j -d sat -a /dev/loop0": "unknown-device.json",
	}}
	err := NewSmartctl(executor, log.Default()).StartShortTest("/dev/loop0")

	assert.EqualError(t, err, "/dev/loop0: Unable to detect device type")
	assert.Len(t, executor.calls, 2)
}

func TestHealth_SelfTestSupport(t *testing.T) {
	executor := &ExecutorStub{responses: map[string]string{
		"-j -a /dev/sda": "ata-self-test-unsupported.json",
		"-j -a /dev/sdb": "ata-self-test-done.json",
	}}
	smartctl := NewSmartctl(executor, log.Default())

	unsupported := smartctl.Health("/dev/sda")
	assert.True(t, unsupported.Available)
	assert.True(t, *unsupported.Passed)
	assert.False(t, unsupported.SelfTestSupported)
	assert.Equal(t, int64(0), *unsupported.CrcErrors)

	assert.True(t, smartctl.Health("/dev/sdb").SelfTestSupported)
}

func TestStartShortTest_SelfTestNotSupported(t *testing.T) {
	executor := &ExecutorStub{responses: map[string]string{"-j -a /dev/sda": "ata-self-test-unsupported.json"}}
	err := NewSmartctl(executor, log.Default()).StartShortTest("/dev/sda")

	assert.EqualError(t, err, "this disk does not support self-tests")
	assert.Equal(t, []string{"-j -a /dev/sda"}, executor.calls)
}

func TestStartShortTest_FailureWithoutMessage(t *testing.T) {
	executor := &ExecutorStub{responses: map[string]string{
		"-j -a /dev/sda":       "ata-self-test-done.json",
		"-j -t short /dev/sda": "ata-command-failed.json",
	}}
	err := NewSmartctl(executor, log.Default()).StartShortTest("/dev/sda")

	assert.EqualError(t, err, "smartctl failed with exit status 4")
}

func TestHealth_NvmeSelfTestDone(t *testing.T) {
	executor := &ExecutorStub{responses: map[string]string{"-j -a /dev/nvme0n1": "nvme-self-test-done.json"}}
	health := NewSmartctl(executor, log.Default()).Health("/dev/nvme0n1")

	assert.True(t, health.Available)
	assert.True(t, health.SelfTestSupported)
	assert.True(t, *health.Passed)
	assert.Equal(t, int64(17283), *health.PowerOnHours)
	assert.Equal(t, int64(31), *health.Temperature)
	assert.Equal(t, int64(0), *health.MediaErrors)
	assert.Equal(t, int64(100), *health.AvailableSpare)
	assert.Equal(t, int64(0), *health.PercentageUsed)
	assert.Nil(t, health.Reallocated)
	assert.Nil(t, health.CrcErrors)
	assert.False(t, health.SelfTest.Running)
	assert.Equal(t, "Short", health.SelfTest.LastType)
	assert.Equal(t, "Completed without error", health.SelfTest.LastStatus)
	assert.True(t, *health.SelfTest.LastPassed)
	assert.Equal(t, int64(17283), *health.SelfTest.LastHours)
	passed := true
	assert.Len(t, health.Log, 5)
	assert.Equal(t, model.SmartLogEntry{Type: "Short", Status: "Completed without error", Passed: &passed, Hours: 17283}, health.Log[0])
}

func TestHealth_NvmeSelfTestRunning(t *testing.T) {
	executor := &ExecutorStub{responses: map[string]string{"-j -a /dev/nvme0n1": "nvme-self-test-running.json"}}
	health := NewSmartctl(executor, log.Default()).Health("/dev/nvme0n1")

	assert.True(t, health.SelfTest.Running)
	assert.Equal(t, 60, health.SelfTest.RemainingPercent)
}

func TestStartShortTest_AlreadyRunning(t *testing.T) {
	executor := &ExecutorStub{responses: map[string]string{
		"-j -a /dev/nvme0n1":       "nvme-self-test-running.json",
		"-j -t short /dev/nvme0n1": "nvme-self-test-in-progress.json",
	}}
	err := NewSmartctl(executor, log.Default()).StartShortTest("/dev/nvme0n1")

	assert.EqualError(t, err, "a self-test is already running")
	assert.Equal(t, []string{"-j -a /dev/nvme0n1"}, executor.calls)
}
