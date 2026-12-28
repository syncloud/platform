import { mount } from '@vue/test-utils'
import axios from 'axios'
import MockAdapter from 'axios-mock-adapter'
import flushPromises from 'flush-promises'
import DefaultApp from '../../src/views/DefaultApp.vue'

jest.setTimeout(30000)

const installed = [
  { id: 'nextcloud', name: 'Nextcloud', icon: '/images/nextcloud-128.png' },
  { id: 'wordpress', name: 'WordPress', icon: '/images/wordpress-128.png' }
]

function mountDefaultApp (showError) {
  return mount(DefaultApp, {
    attachTo: document.body,
    global: {
      stubs: {
        Error: {
          template: '<span/>',
          methods: {
            showAxios: showError
          }
        }
      }
    }
  })
}

function option (wrapper, id) {
  return wrapper.find('[data-testid="defaultapp-option-' + id + '"]')
}

test('Show installed apps with the current default selected', async () => {
  const showError = jest.fn()
  const mock = new MockAdapter(axios)
  mock.onGet('/rest/apps/installed').reply(200, { data: installed })
  mock.onGet('/rest/default_app').reply(200, { success: true, data: { app: 'wordpress', url: 'https://www.example.com' } })

  const wrapper = mountDefaultApp(showError)
  await flushPromises()

  expect(showError).toHaveBeenCalledTimes(0)
  expect(option(wrapper, 'none').attributes('aria-checked')).toBe('false')
  expect(option(wrapper, 'nextcloud').attributes('aria-checked')).toBe('false')
  expect(option(wrapper, 'wordpress').attributes('aria-checked')).toBe('true')
  expect(wrapper.find('[data-testid="defaultapp-url"]').text()).toBe('https://www.example.com')

  wrapper.unmount()
})

test('Select an app', async () => {
  const showError = jest.fn()
  let posted
  const mock = new MockAdapter(axios)
  mock.onGet('/rest/apps/installed').reply(200, { data: installed })
  mock.onGet('/rest/default_app').reply(200, { success: true, data: { app: '', url: 'https://www.example.com' } })
  mock.onPost('/rest/default_app').reply(config => {
    posted = JSON.parse(config.data)
    return [200, { success: true, data: { app: posted.app, url: 'https://www.example.com' } }]
  })

  const wrapper = mountDefaultApp(showError)
  await flushPromises()
  expect(option(wrapper, 'none').attributes('aria-checked')).toBe('true')

  await option(wrapper, 'nextcloud').trigger('click')
  await flushPromises()

  expect(showError).toHaveBeenCalledTimes(0)
  expect(posted).toEqual({ app: 'nextcloud' })
  expect(option(wrapper, 'nextcloud').attributes('aria-checked')).toBe('true')
  expect(option(wrapper, 'none').attributes('aria-checked')).toBe('false')

  wrapper.unmount()
})

test('Select none', async () => {
  const showError = jest.fn()
  let posted
  const mock = new MockAdapter(axios)
  mock.onGet('/rest/apps/installed').reply(200, { data: installed })
  mock.onGet('/rest/default_app').reply(200, { success: true, data: { app: 'wordpress', url: 'https://www.example.com' } })
  mock.onPost('/rest/default_app').reply(config => {
    posted = JSON.parse(config.data)
    return [200, { success: true, data: { app: posted.app, url: 'https://www.example.com' } }]
  })

  const wrapper = mountDefaultApp(showError)
  await flushPromises()

  await option(wrapper, 'none').trigger('click')
  await flushPromises()

  expect(posted).toEqual({ app: '' })
  expect(option(wrapper, 'none').attributes('aria-checked')).toBe('true')
  expect(option(wrapper, 'wordpress').attributes('aria-checked')).toBe('false')

  wrapper.unmount()
})

test('Keep the selection when saving fails', async () => {
  const showError = jest.fn()
  const mock = new MockAdapter(axios)
  mock.onGet('/rest/apps/installed').reply(200, { data: installed })
  mock.onGet('/rest/default_app').reply(200, { success: true, data: { app: 'wordpress', url: 'https://www.example.com' } })
  mock.onPost('/rest/default_app').reply(400, { success: false, message: 'nextcloud is not installed' })

  const wrapper = mountDefaultApp(showError)
  await flushPromises()

  await option(wrapper, 'nextcloud').trigger('click')
  await flushPromises()

  expect(showError).toHaveBeenCalledTimes(1)
  expect(option(wrapper, 'wordpress').attributes('aria-checked')).toBe('true')
  expect(option(wrapper, 'nextcloud').attributes('aria-checked')).toBe('false')

  wrapper.unmount()
})

test('Show no apps when none are installed', async () => {
  const showError = jest.fn()
  const mock = new MockAdapter(axios)
  mock.onGet('/rest/apps/installed').reply(200, { data: null })
  mock.onGet('/rest/default_app').reply(200, { success: true, data: { app: '', url: 'https://www.example.com' } })

  const wrapper = mountDefaultApp(showError)
  await flushPromises()

  expect(showError).toHaveBeenCalledTimes(0)
  expect(wrapper.findAll('[role="radio"]').length).toBe(1)
  expect(option(wrapper, 'none').attributes('aria-checked')).toBe('true')

  wrapper.unmount()
})
