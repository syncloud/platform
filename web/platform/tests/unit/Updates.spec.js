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

function buster (upgrading, rebootPending) {
  return {
    data: {
      release: { id: 'debian', version_id: '10', codename: 'buster', pretty_name: 'Debian GNU/Linux 10 (buster)' },
      target: 'bookworm',
      target_name: 'Debian GNU/Linux 12 (bookworm)',
      upgrading: upgrading,
      reboot_pending: rebootPending
    },
    success: true
  }
}

async function mountWithOs (os) {
  const showError = jest.fn()
  const mock = new MockAdapter(axios)
  mock.onGet('/rest/os').reply(200, os)
  mock.onGet('/rest/app').reply(200, {
    data: {
      app: { id: 'platform', name: 'Platform', required: true, ui: false, url: 'http://platform.odroid-c2.syncloud.it' },
      current_version: '1',
      installed_version: '1'
    },
    success: true
  })
  mock.onGet('/rest/installer/version').reply(200, { data: { store_version: '3', installed_version: '3' }, success: true })
  mock.onGet('/rest/installer/status').reply(200, { success: true, data: { is_running: false } })
  mock.onGet('/rest/job/status').reply(200, { success: true, data: { status: 'Idle' } })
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
  await flushPromises()
  expect(showError).toHaveBeenCalledTimes(0)
  return wrapper
}

test('Shows the Debian release', async () => {
  const wrapper = await mountWithOs(bookworm)
  expect(wrapper.find('[data-testid="updates-os-name"]').text()).toBe('Debian GNU/Linux 12 (bookworm)')
  expect(wrapper.find('[data-testid="updates-os-upgrade"]').exists()).toBe(false)
  wrapper.unmount()
})

test('Buster says it upgrades at night', async () => {
  const wrapper = await mountWithOs(buster(false, false))
  expect(wrapper.find('[data-testid="updates-os-name"]').text()).toBe('Debian GNU/Linux 10 (buster)')
  expect(wrapper.find('[data-testid="updates-os-upgrade"]').text()).toContain('Debian GNU/Linux 12 (bookworm)')
  wrapper.unmount()
})

test('Shows an os upgrade in progress', async () => {
  const wrapper = await mountWithOs(buster(true, false))
  expect(wrapper.find('[data-testid="updates-os-upgrading"]').exists()).toBe(true)
  expect(wrapper.find('[data-testid="updates-os-upgrade"]').exists()).toBe(false)
  wrapper.unmount()
})

test('Shows the restart that finishes an os upgrade', async () => {
  const wrapper = await mountWithOs(buster(false, true))
  expect(wrapper.find('[data-testid="updates-os-reboot"]').exists()).toBe(true)
  wrapper.unmount()
})

test('Update platform', async () => {
  let upgraded = false
  const showError = jest.fn()

  const mock = new MockAdapter(axios)
  mock.onGet('/rest/os').reply(200, bookworm)

  mock.onGet('/rest/app').reply(function (_) {
    return [200, {
      data: {
        app: {
          id: 'platform',
          name: 'Platform',
          required: true,
          ui: false,
          url: 'http://platform.odroid-c2.syncloud.it'
        },
        current_version: '1',
        installed_version: '2'
      },
      success: true
    }]
  })

  mock.onGet('/rest/installer/version').reply(200,
    {
      data: {
        store_version: '3',
        installed_version: '3'
      },
      success: true
    }
  )
  mock.onPost('/rest/app/upgrade').reply(function (_) {
    upgraded = true
    return [200, { success: true }]
  })
  
  let statusCalled = false
  mock.onGet('/rest/installer/status').reply(function (_) {
    statusCalled = true
    return [200, { success: true, data: { is_running: false } }]
  })
  
  const wrapper = mount(Updates,
    {
      attachTo: document.body,
      global: {
        stubs: {
          Error: {
            template: '<span/>',
            methods: {
              showAxios: showError
            }
          },
          Switch: true,
          Dialog: true
        }
      }
    }
  )

  await flushPromises()

  expect(wrapper.find('#btn_platform_upgrade').exists()).toBe(true)
  expect(wrapper.find('#btn_installer_upgrade').exists()).toBe(false)

  await wrapper.find('#btn_platform_upgrade').trigger('click')

  await flushPromises()

  expect(showError).toHaveBeenCalledTimes(0)
  expect(upgraded).toBe(true)
  expect(statusCalled).toBeTruthy()
  wrapper.unmount()
})

test('Update installer', async () => {
  let upgraded = false
  const showError = jest.fn()

  const mock = new MockAdapter(axios)
  mock.onGet('/rest/os').reply(200, bookworm)

  mock.onGet('/rest/app').reply(function (_) {
    return [200, {
      data: {
        app: {
          id: 'platform',
          name: 'Platform',
          required: true,
          ui: false,
          url: 'http://platform.odroid-c2.syncloud.it'
        },
        current_version: '1',
        installed_version: '1'
      },
      success: true
    }]
  })

  mock.onGet('/rest/installer/version').reply(200,
    {
      data: {
        store_version: '2',
        installed_version: '3'
      },
      success: true
    }
  )
  mock.onPost('/rest/installer/upgrade').reply(function (_) {
    upgraded = true
    return [200, { success: true }]
  })
  let statusCalled = false
  mock.onGet('/rest/job/status').reply(function (_) {
    statusCalled = true
    return [200, {success: true, data:{status: "Idle"}}]
  })
  
  const wrapper = mount(Updates,
    {
      attachTo: document.body,
      global: {
        stubs: {
          Error: {
            template: '<span/>',
            methods: {
              showAxios: showError
            }
          },
          Switch: true,
          Dialog: true
        }
      }
    }
  )
  await flushPromises()

  expect(wrapper.find('#btn_platform_upgrade').exists()).toBe(false)
  expect(wrapper.find('#btn_installer_upgrade').exists()).toBe(true)

  await wrapper.find('#btn_installer_upgrade').trigger('click')

  await flushPromises()

  expect(showError).toHaveBeenCalledTimes(0)
  expect(upgraded).toBe(true)
  expect(statusCalled).toBeTruthy()
  wrapper.unmount()
})

test('Update installer error', async () => {
  const showError = jest.fn()

  const mock = new MockAdapter(axios)
  mock.onGet('/rest/os').reply(200, bookworm)

  mock.onGet('/rest/app').reply(function (_) {
    return [200, {
      data: {
        app: {
          id: 'platform',
          name: 'Platform',
          required: true,
          ui: false,
          url: 'http://platform.odroid-c2.syncloud.it'
        },
        current_version: '1',
        installed_version: '1'
      },
      success: true
    }]
  })

  mock.onGet('/rest/installer/version').reply(200,
    {
      data: {
        store_version: '2',
        installed_version: '3'
      },
      success: true
    }
  )
  mock.onPost('/rest/installer/upgrade').reply(function (_) {
    return [500, { success: false }]
  })

  const wrapper = mount(Updates,
    {
      attachTo: document.body,
      global: {
        stubs: {
          Error: {
            template: '<span/>',
            methods: {
              showAxios: showError
            }
          },
          Switch: true,
          Dialog: true
        }
      }
    }
  )

  await flushPromises()

  await wrapper.find('#btn_installer_upgrade').trigger('click')
  await flushPromises()

  expect(showError).toHaveBeenCalledTimes(1)
  wrapper.unmount()
})

test('Platform upgrade in progress on open', async () => {
  const showError = jest.fn()

  const mock = new MockAdapter(axios)
  mock.onGet('/rest/os').reply(200, bookworm)

  mock.onGet('/rest/app').reply(200, {
    data: {
      app: { id: 'platform', name: 'Platform', required: true, ui: false, url: 'http://platform.odroid-c2.syncloud.it' },
      current_version: '880',
      installed_version: '876'
    },
    success: true
  })
  mock.onGet('/rest/installer/version').reply(200, { data: { store_version: '3', installed_version: '3' }, success: true })
  mock.onGet('/rest/installer/status').reply(200, {
    success: true,
    data: { is_running: true, progress: { platform: { app: 'platform', summary: 'Downloading', indeterminate: false, percentage: 40 } } }
  })
  mock.onGet('/rest/job/status').reply(200, { success: true, data: { status: 'Idle' } })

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

  await flushPromises()

  expect(showError).toHaveBeenCalledTimes(0)
  expect(wrapper.find('#btn_platform_upgrade').exists()).toBe(false)
  expect(wrapper.find('#platform_progress').exists()).toBe(true)
  expect(wrapper.find('#platform_progress_summary').text()).toBe('Downloading')
  wrapper.unmount()
})

test('Installer upgrade in progress on open', async () => {
  const showError = jest.fn()

  const mock = new MockAdapter(axios)
  mock.onGet('/rest/os').reply(200, bookworm)

  mock.onGet('/rest/app').reply(200, {
    data: {
      app: { id: 'platform', name: 'Platform', required: true, ui: false, url: 'http://platform.odroid-c2.syncloud.it' },
      current_version: '1',
      installed_version: '1'
    },
    success: true
  })
  mock.onGet('/rest/installer/version').reply(200, { data: { store_version: '2', installed_version: '3' }, success: true })
  mock.onGet('/rest/installer/status').reply(200, { success: true, data: { is_running: false } })
  mock.onGet('/rest/job/status').reply(200, { success: true, data: { status: 'Busy', name: 'installer.upgrade' } })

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

  await flushPromises()

  expect(showError).toHaveBeenCalledTimes(0)
  expect(wrapper.find('#btn_installer_upgrade').exists()).toBe(false)
  expect(wrapper.find('#installer_progress').exists()).toBe(true)
  expect(wrapper.find('#installer_progress_summary').text()).toBe('Upgrading')
  wrapper.unmount()
})
