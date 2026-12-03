import { mount } from '@vue/test-utils'
import axios from 'axios'
import MockAdapter from 'axios-mock-adapter'
import flushPromises from 'flush-promises'
import Updates from '../../src/views/Updates.vue'

jest.setTimeout(30000)

const bookworm = {
  data: {
    release: { id: 'debian', version_id: '12', codename: 'bookworm', pretty_name: 'Debian GNU/Linux 12 (bookworm)' },
    upgrading: false,
    reboot_pending: false
  },
  success: true
}

function buster (upgrading, rebootPending, allowed = true) {
  return {
    data: {
      release: { id: 'debian', version_id: '10', codename: 'buster', pretty_name: 'Debian GNU/Linux 10 (buster)' },
      target: 'bookworm',
      target_name: 'Debian GNU/Linux 12 (bookworm)',
      allowed: allowed,
      upgrading: upgrading,
      reboot_pending: rebootPending
    },
    success: true
  }
}

function setup ({ os = bookworm, platform = ['1', '1'], installer = ['3', '3'], progress = [{ running: false }] } = {}) {
  const showError = jest.fn()
  const mock = new MockAdapter(axios)
  const calls = { upgrade: 0, progress: 0 }
  mock.onGet('/rest/os').reply(200, os)
  mock.onGet('/rest/app').reply(200, {
    data: {
      app: { id: 'platform', name: 'Platform', required: true, ui: false, url: 'http://platform.odroid-c2.syncloud.it' },
      installed_version: platform[0],
      current_version: platform[1]
    },
    success: true
  })
  mock.onGet('/rest/installer/version').reply(200, { data: { installed_version: installer[0], store_version: installer[1] }, success: true })
  mock.onPost('/rest/upgrade').reply(function (_) {
    calls.upgrade++
    return [200, { success: true, data: 'submitted' }]
  })
  mock.onGet('/rest/upgrade').reply(function (_) {
    const response = progress[Math.min(calls.progress, progress.length - 1)]
    calls.progress++
    return [200, { success: true, data: response }]
  })
  const wrapper = mount(Updates, {
    attachTo: document.body,
    global: {
      stubs: {
        Error: { template: '<span/>', methods: { showAxios: showError } },
        Switch: true,
        Dialog: true
      }
    }
  })
  return { wrapper, showError, calls }
}

test('Shows the Debian release', async () => {
  const { wrapper, showError } = setup()
  await flushPromises()
  expect(wrapper.find('[data-testid="updates-os-name"]').text()).toBe('Debian GNU/Linux 12 (bookworm)')
  expect(wrapper.find('[data-testid="updates-os-upgrade"]').exists()).toBe(false)
  expect(showError).toHaveBeenCalledTimes(0)
  wrapper.unmount()
})

test('Nothing to upgrade has no button', async () => {
  const { wrapper } = setup()
  await flushPromises()
  expect(wrapper.find('[data-testid="updates-upgrade"]').exists()).toBe(false)
  expect(wrapper.find('[data-testid="updates-platform-available"]').exists()).toBe(false)
  expect(wrapper.find('[data-testid="updates-installer-available"]').exists()).toBe(false)
  wrapper.unmount()
})

test('Buster offers the os upgrade', async () => {
  const { wrapper } = setup({ os: buster(false, false) })
  await flushPromises()
  expect(wrapper.find('[data-testid="updates-os-name"]').text()).toBe('Debian GNU/Linux 10 (buster)')
  expect(wrapper.find('[data-testid="updates-os-upgrade"]').text()).toContain('Debian GNU/Linux 12 (bookworm)')
  expect(wrapper.find('[data-testid="updates-upgrade"]').exists()).toBe(true)
  wrapper.unmount()
})

test('Buster not enabled by redirect yet is not offered the os upgrade', async () => {
  const { wrapper } = setup({ os: buster(false, false, false) })
  await flushPromises()
  expect(wrapper.find('[data-testid="updates-os-not-yet"]').text()).toContain('Debian GNU/Linux 12 (bookworm)')
  expect(wrapper.find('[data-testid="updates-os-upgrade"]').exists()).toBe(false)
  expect(wrapper.find('[data-testid="updates-upgrade"]').exists()).toBe(false)
  wrapper.unmount()
})

test('Shows an os upgrade in progress', async () => {
  const { wrapper } = setup({ os: buster(true, false) })
  await flushPromises()
  expect(wrapper.find('[data-testid="updates-os-upgrading"]').exists()).toBe(true)
  expect(wrapper.find('[data-testid="updates-os-upgrade"]').exists()).toBe(false)
  expect(wrapper.find('[data-testid="updates-upgrade"]').exists()).toBe(false)
  wrapper.unmount()
})

test('Shows the restart that finishes an os upgrade', async () => {
  const { wrapper } = setup({ os: buster(false, true) })
  await flushPromises()
  expect(wrapper.find('[data-testid="updates-os-reboot"]').exists()).toBe(true)
  wrapper.unmount()
})

test('One button upgrades everything that is available', async () => {
  const { wrapper, showError, calls } = setup({
    platform: ['1', '2'],
    installer: ['3', '4'],
    progress: [{ running: false }, { running: true, step: 'platform' }, { running: false }]
  })
  await flushPromises()
  expect(wrapper.find('[data-testid="updates-platform-available"]').text()).toContain('2')
  expect(wrapper.find('[data-testid="updates-installer-available"]').text()).toContain('4')
  expect(wrapper.findAll('[data-testid="updates-upgrade"]')).toHaveLength(1)

  await wrapper.find('[data-testid="updates-upgrade"]').trigger('click')
  await flushPromises()

  expect(calls.upgrade).toBe(1)
  expect(calls.progress).toBeGreaterThan(0)
  expect(showError).toHaveBeenCalledTimes(0)
  wrapper.unmount()
})

test('Shows the step in progress', async () => {
  const { wrapper } = setup({
    platform: ['1', '2'],
    progress: [{ running: false }, { running: true, step: 'installer' }]
  })
  await flushPromises()
  await wrapper.find('[data-testid="updates-upgrade"]').trigger('click')
  await flushPromises()
  expect(wrapper.find('[data-testid="updates-progress"]').exists()).toBe(true)
  expect(wrapper.find('[data-testid="updates-upgrade"]').exists()).toBe(false)
  wrapper.unmount()
})

test('Resumes an upgrade in progress on open', async () => {
  const { wrapper, calls } = setup({
    os: buster(true, false),
    progress: [{ running: true, step: 'os' }]
  })
  await flushPromises()
  expect(calls.progress).toBeGreaterThan(0)
  expect(wrapper.find('[data-testid="updates-progress-summary"]').exists()).toBe(true)
  expect(wrapper.find('[data-testid="updates-upgrade"]').exists()).toBe(false)
  wrapper.unmount()
})

test('Shows a failed step', async () => {
  const { wrapper, showError } = setup({
    platform: ['1', '2'],
    progress: [{ running: false, error: 'installer: download failed' }]
  })
  await flushPromises()
  await wrapper.find('[data-testid="updates-upgrade"]').trigger('click')
  await flushPromises()
  expect(showError).toHaveBeenCalledTimes(1)
  expect(showError.mock.calls[0][0].response.data.message).toBe('installer: download failed')
  wrapper.unmount()
})
