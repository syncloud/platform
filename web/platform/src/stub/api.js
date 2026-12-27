import { createServer, Model, Response } from 'miragejs'
import { storageStub } from './storage'
const domain = 'syncloud.it'
const state = {
  loggedIn: true,
  credentials: {
    username: '11',
    password: '2'
  },
  admin: new URLSearchParams(window.location.search).get('admin') !== 'false',
  jobStatusRunning: false,
  installerIsRunning: true,
  installerUpgradeCounter: 0,
  systemUpgradeSteps: [],
  availableAppsSuccess: true,
  activated: true,
  accessSuccess: true,
  diskActionSuccess: true,
  diskLastError: true,
  diskSpaceLow: true
}

const store = {
  data: [
    {
      app: {
        id: 'wordpress',
        name: 'WordPress',
        icon: '/images/wordpress-128.png',
        required: true,
        ui: false,
        url: 'https://wordpress.odroid-c2.' + domain
      },
      current_version: '2',
      installed_version: '1'
    },
    {
      app: {
        id: 'bitwarden',
        name: 'Bitwarden',
        icon: '/images/bitwarden-128.png',
        required: false,
        ui: true,
        url: 'https://bitwarden.odroid-c2.' + domain
      },
      current_version: '1',
      installed_version: '2'
    },
    {
      app: {
        id: 'paperless',
        name: 'Paperless',
        icon: '/images/paperless-128.png',
        required: false,
        ui: true,
        url: 'https://paperless.odroid-c2.' + domain
      },
      current_version: '1',
      installed_version: '2'
    },
    {
      app: {
        id: 'nextcloud',
        name: 'Nextcloud',
        icon: '/images/nextcloud-128.png',
        required: false,
        ui: true,
        url: 'https://nextcloud.odroid-c2.' + domain
      },
      current_version: '1',
      installed_version: '2'
    },
    {
      app: {
        id: 'jellyfin',
        name: 'Jellyfin',
        icon: '/images/jellyfin-128.png',
        required: false,
        ui: true,
        url: 'https://jellyfin.odroid-c2.' + domain
      },
      current_version: '1',
      installed_version: '2'
    },
    {
      app: {
        id: 'photoprism',
        name: 'PhotoPrism',
        icon: '/images/photoprism-128.png',
        required: false,
        ui: true,
        url: 'https://photoprism.odroid-c2.' + domain
      },
      current_version: '1',
      installed_version: '2'
    },
    {
      app: {
        id: 'gogs',
        name: 'Gogs',
        icon: '/images/gogs-128.png',
        required: false,
        ui: true,
        url: 'https://gogs.odroid-c2.' + domain
      },
      current_version: '1',
      installed_version: '2'
    },
    {
      app: {
        id: 'files',
        name: 'Files',
        icon: '/images/files-128.png',
        required: false,
        ui: true,
        url: 'https://files.odroid-c2.' + domain
      },
      current_version: '1',
      installed_version: '2'
    },
    {
      app: {
        id: 'platform',
        name: 'Platform',
        icon: '/images/penguin.png',
        required: true,
        ui: false,
        url: 'https://platform.odroid-c2.' + domain
      },
      current_version: '880',
      installed_version: '876'
    },
    {
      app: {
        id: 'installer',
        name: 'Installer',
        icon: '/images/penguin.png',
        required: true,
        ui: false,
        url: 'https://installer.odroid-c2.' + domain
      },
      current_version: '78',
      installed_version: '75'
    }
  ]
}

const installer = {
  data: {
    installed_version: 1,
    store_version: 2
  }
}
const installedApps = new Set(['wordpress'])

const appCenterDataError = {
  message: 'error',
  success: false
}

const deviceUrl = {
  data: 'https://test.' + domain,
  success: true
}

let customProxies = [
  { name: 'files', host: '192.168.1.10', port: 8080, https: false },
  { name: 'music', host: '192.168.1.11', port: 8443, https: true }
]

let timezone = 'UTC'

let stubUsers = [
  { username: 'admin', email: 'admin@' + domain, admin: true, groups: [] },
  { username: 'alice', email: 'alice@' + domain, admin: false, groups: ['family'] },
  { username: 'bob', email: 'bob@example.com', admin: false, groups: [] }
]

const stubPasskeys = {
  [state.credentials.username]: [
    { id: 1, description: 'Firefox on Android', created: '2026-11-14T21:45:00Z', last_used: '2026-11-15T09:12:00Z' },
    { id: 2, description: 'Chrome on Windows', created: '2026-10-02T18:20:00Z', last_used: null }
  ],
  alice: [
    { id: 3, description: 'Safari on iOS', created: '2026-09-21T07:05:00Z', last_used: '2026-11-01T12:00:00Z' }
  ]
}

function passkeysOf (username) {
  stubPasskeys[username] = stubPasskeys[username] || []
  return stubPasskeys[username]
}

function removePasskey (username, id) {
  stubPasskeys[username] = passkeysOf(username).filter(p => p.id !== id)
}

let stubGroups = [
  { name: 'syncloud', members: ['admin'] },
  { name: 'family', members: ['alice'] }
]

function weakPassword (password) {
  return !password || password.length < 8 || !/[a-zA-Z]/.test(password) || !/[0-9]/.test(password)
}

function syncGroupMembers () {
  stubGroups.forEach(group => {
    if (group.name === 'syncloud') {
      group.members = stubUsers.filter(u => u.admin).map(u => u.username)
    } else {
      group.members = stubUsers.filter(u => u.groups.includes(group.name)).map(u => u.username)
    }
  })
}

function validateDeviceCredentials (username, password) {
  const errors = []
  if (!username || username.length < 3) {
    errors.push({ parameter: 'device_username', messages: ['less than 3 characters'] })
  } else if (username.toLowerCase() !== username) {
    errors.push({ parameter: 'device_username', messages: ['use lower case username'] })
  }
  if (!password || password.length < 7) {
    errors.push({ parameter: 'device_password', messages: ['less than 7 characters'] })
  }
  return errors
}

let backups = [
  { path: '/data/platform/backup', file: 'files-2019-0515-123506.tar.gz' },
  { path: '/data/platform/backup', file: 'nextcloud-2019-0515-123506.tar.gz' },
  { path: '/data/platform/backup', file: 'diaspora-2019-0512-103501.tar.gz' },
  { path: '/data/platform/backup', file: 'nextcloud-2019-0521-113502.tar.gz' },
  { path: '/data/platform/backup', file: 'nextcloud-2019-0201-122500.tar.gz' },
  { path: '/data/platform/backup', file: 'files-2019-0415-123506.tar.gz' }
]

const networkInterfaces = {
  data: [
    {
      name: 'eth0',
      addresses: [
        '172.17.0.2'
      ]
    },
    {
      name: 'wifi0',
      addresses: [
        // '172.17.0.2',
        // '172.17.0.3',
        // 'fe80::42:acff:fe11:2%eth0',
        // 'fe80::42:acff:fe11:11'
      ]
    }
  ],
  success: true
}

const accessData = {
  data: {
    relay_enabled: true,
    relay_used_bytes: 7408818586,
    relay_limit_bytes: 10737418240,
    ipv4_enabled: true,
    ipv4_public: true
    // access_port: 443
    // public_ip: '111.111.111.111'
  },
  success: true
}

const disksData = {
  data: [
    {
      name: 'Disk 1',
      device: '/dev/sda',
      active: true,
      size: '100G',
      has_errors: false,
      raid: 'raid10',
      partitions: [
        { size: '512M', device: '/dev/sda1', mount_point: '', active: false, fs_type: 'vfat', extendable: false },
        { size: '49.5G', device: '/dev/sda2', mount_point: '', active: false, fs_type: 'ext4', extendable: false },
        { size: '50G', device: '/dev/sda3', mount_point: '', active: false, fs_type: 'btrfs', extendable: false }
      ]
    },
    {
      name: 'Disk 2',
      device: '/dev/sdb',
      active: true,
      size: '100G',
      raid: 'raid10',
      partitions: [
        { size: '100G', device: '/dev/sdb1', mount_point: '', active: false, fs_type: 'ext4', extendable: true }
      ]
    },
    {
      name: 'Seagate Expansion Desk with a rather long product name',
      device: '/dev/sdc',
      active: true,
      size: '100G',
      raid: 'raid10',
      partitions: [
        { size: '30G', device: '/dev/sdc1', mount_point: '', active: false, fs_type: 'ext4', extendable: false },
        { size: '70G', device: '/dev/sdc2', mount_point: '', active: false, fs_type: 'exfat', extendable: false }
      ]
    },
    {
      name: 'Disk 4',
      device: '/dev/sdd',
      active: true,
      size: '100G',
      raid: 'raid10',
      partitions: [
        { size: '25G', device: '/dev/sdd1', mount_point: '', active: false, fs_type: 'ext4', extendable: false },
        { size: '25G', device: '/dev/sdd2', mount_point: '', active: false, fs_type: 'ext4', extendable: false },
        { size: '25G', device: '/dev/sdd3', mount_point: '', active: false, fs_type: 'ext4', extendable: false },
        { size: '25G', device: '/dev/sdd4', mount_point: '', active: false, fs_type: 'ext4', extendable: false }
      ]
    }
  ],
  success: true
}

const disksDataError = {
  message: 'error',
  success: false
}

const bootDiskData = {
  data: {
    device: '/dev/mmcblk0p2',
    size: '2G',
    extendable: true
  },
  success: true
}

const installerProgress = {
  success: true,
  data: {
    progress: {
      wordpress: {
        app: 'wordpress',
        action: 'Install',
        summary: 'Downloading',
        indeterminate: false,
        percentage: 10
      },
      platform: {
        app: 'platform',
        action: 'Upgrade',
        summary: 'Downloading',
        indeterminate: false,
        percentage: 10
      }
    }
  }
}

export function mock () {
  const storageRoutes = storageStub(new URLSearchParams(window.location.search).get('storage'))
  createServer({
    models: {
      author: Model
    },
    routes () {
      this.get('/rest/oidc/login', function (_schema, _request) {
        state.loggedIn = true
        return new Response(200, {}, { message: 'OK' })
      })
      this.get('/rest/2fa', function (_schema, _request) {
        return new Response(200, {}, { success: true, data: { enabled: state.twoFactorEnabled || false, authelia_url: 'https://auth.test.' + domain } })
      })
      this.post('/rest/2fa', function (_schema, request) {
        const attrs = JSON.parse(request.requestBody)
        state.twoFactorEnabled = attrs.enabled
        return new Response(200, {}, { success: true, data: 'OK' })
      })
      this.get('/rest/mail_relay', function (_schema, _request) {
        return new Response(200, {}, { success: true, data: { enabled: state.mailRelayEnabled || false } })
      })
      this.post('/rest/mail_relay', function (_schema, request) {
        const attrs = JSON.parse(request.requestBody)
        state.mailRelayEnabled = attrs.enabled
        return new Response(200, {}, { success: true, data: 'OK' })
      })
      this.get('/rest/default_app', function (_schema, _request) {
        return new Response(200, {}, { success: true, data: { app: state.defaultApp || '', url: 'https://www.example.' + domain } })
      })
      this.post('/rest/default_app', function (_schema, request) {
        const attrs = JSON.parse(request.requestBody)
        if (attrs.app !== '' && !installedApps.has(attrs.app)) {
          return new Response(400, {}, { success: false, message: attrs.app + ' is not installed' })
        }
        state.defaultApp = attrs.app
        return new Response(200, {}, { success: true, data: { app: state.defaultApp, url: 'https://www.example.' + domain } })
      })
      this.get('/rest/user', function (_schema, _request) {
        if (!state.activated) {
          return new Response(501, {}, { message: 'Not activated' })
        } else {
          if (state.loggedIn) {
            return new Response(200, {}, { success: true, data: { admin: state.admin, username: state.credentials.username } })
          } else {
            return new Response(401, {}, { message: 'Authentication failed' })
          }
        }
      })
      this.post('/rest/logout', function (_schema, _request) {
        state.loggedIn = false
        return new Response(200, {}, { message: 'OK' })
      })
      this.get('/rest/activation/status', function (_schema, _request) {
        console.debug('activated: ' + state.activated)
        return new Response(200, {}, { data: { activated: state.activated, device_url: window.location.origin } })
        // return new Response(500, {}, { message: "unknown activation status" })
      })
      this.get('/rest/apps/installed', function (_schema, _request) {
        if (state.activated) {
          const apps = store.data.filter(app => installedApps.has(app.app.id)).map(info => info.app)
          return new Response(200, {}, { data: apps })
        } else {
          return new Response(501, {}, { message: 'Not activated' })
        }
      })
      this.get('/rest/app', function (_schema, request) {
        console.debug(request.queryParams.app_id)
        const info = store.data.find(info => info.app.id === request.queryParams.app_id)
        console.debug(info)
        if (!installedApps.has(info.app.id)) {
          info.installed_version = null
        } else {
          info.installed_version = '1'
        }
        if (!info.app.description) {
          info.app.description = 'Self-hosted ' + info.app.name + ' running on your Syncloud device. Manage, back up and access it securely from anywhere.'
        }
        return new Response(200, {}, { data: info })
      })
      this.get('/rest/installer/version', function (_schema, _request) {
        return new Response(200, {}, installer)
      })
      this.get('/rest/os', function (_schema, _request) {
        return new Response(200, {}, {
          success: true,
          data: {
            release: { id: 'debian', version_id: '10', codename: 'buster', pretty_name: 'Debian GNU/Linux 10 (buster)' },
            target: 'bookworm',
            target_name: 'Debian GNU/Linux 12 (bookworm)',
            allowed: true,
            upgrading: false,
            reboot_pending: false
          }
        })
      })
      this.post('/rest/app/upgrade', function (_schema, request) {
        state.installerIsRunning = true
        const attrs = JSON.parse(request.requestBody)
        installerProgress.data.progress[attrs.app_id] = {
          app: attrs.app_id,
          action: 'Upgrade'
        }
        return new Response(200, {}, { success: true })
      })
      this.post('/rest/app/install', function (_schema, request) {
        state.installerIsRunning = true
        const attrs = JSON.parse(request.requestBody)
        installedApps.add(attrs.app_id)
        installerProgress.data.progress[attrs.app_id] = {
          app: attrs.app_id,
          action: 'Install'
        }
        return new Response(200, {}, { success: true })
      })
      this.post('/rest/app/remove', function (_schema, request) {
        state.installerIsRunning = true
        const attrs = JSON.parse(request.requestBody)
        installedApps.delete(attrs.app_id)
        installerProgress.data.progress[attrs.app_id] = {
          app: attrs.app_id,
          action: 'Remove'
        }
        return new Response(200, {}, { success: true })
      })
      this.post('/rest/restart', function (_schema, _request) {
        return new Response(200, {}, { success: true })
      })
      this.post('/rest/shutdown', function (_schema, _request) {
        return new Response(200, {}, { success: true })
      })
      this.get('/rest/uptime', function (_schema, _request) {
        return new Response(200, {}, { success: true, data: 12345 })
      })
      this.get('/rest/installer/status', function (_schema, _request) {
        for (const [app, progress] of Object.entries(installerProgress.data.progress)) {
          progress.tick = (progress.tick || 0) + 1
          if (progress.tick <= 5 && progress.action !== 'Remove') {
            progress.indeterminate = false
            progress.summary = 'Downloading'
            progress.percentage = progress.tick * 20
          } else {
            progress.indeterminate = true
            if (progress.action === 'Upgrade') {
              progress.summary = 'Upgrading'
            }
            if (progress.action === 'Remove') {
              progress.summary = 'Removing'
            }
            if (progress.action === 'Install') {
              progress.summary = 'Installing'
            }
          }
          if (progress.tick > 7) {
            delete installerProgress.data.progress[app]
          }
        }
        return new Response(200, {}, { data: installerProgress.data })
      })
      this.post('/rest/backup/create', function (_schema, _request) {
        return new Response(200, {}, {})
      })
      this.get('/rest/job/status', function (_schema, _request) {
        if (state.installerUpgradeCounter > 0) {
          state.installerUpgradeCounter -= 1
          return new Response(200, {}, { success: true, data: { status: 'Busy', name: 'installer.upgrade' } })
        }
        state.jobStatusRunning = !state.jobStatusRunning
        return new Response(200, {}, { success: true, data: { status: state.jobStatusRunning ? 'Busy' : 'Idle', name: 'storage.activate.disks' } })
      })

      this.get('/rest/apps/available', function (_schema, _request) {
        if (state.availableAppsSuccess) {
          const apps = store.data.map(info => info.app)
          return new Response(200, {}, { data: apps })
        } else {
          return new Response(200, {}, appCenterDataError)
        }
      })

      this.get('/rest/device/url', function (_schema, _request) {
        // return new Response(500, {}, deviceUrl)
        return new Response(200, {}, deviceUrl)
      })

      this.post('/rest/deactivate', function (_schema, _request) {
        state.activated = false
        console.debug('activated: ' + state.activated)
        return new Response(200, {}, {})
      })

      this.get('/rest/backup/list', function (_schema, _request) {
        return new Response(200, {}, {
          success: true,
          data: backups
        })
      })

      this.get('/rest/backup/auto', function (_schema, _request) {
        return new Response(200, {}, {
          success: true,
          data: {
            auto: 'no',
            day: 0,
            hour: 0
          }
        })
      })

      this.post('/rest/backup/auto', function (_schema, request) {
        const attrs = JSON.parse(request.requestBody)
        return new Response(200, {}, {
          success: true,
          data: {
            auto: attrs.auto,
            day: attrs.day,
            hour: attrs.auto
          }
        })
      })

      this.post('/rest/backup/remove', function (_schema, request) {
        const attrs = JSON.parse(request.requestBody)
        backups = backups.filter(v => v.file !== attrs.file)
        return new Response(200, {}, {})
      })

      this.post('/rest/backup/restore', function (_schema, _request) {
        return new Response(200, {}, {})
      })

      this.post('/rest/backup/create', function (_schema, _request) {
        return new Response(200, {}, {})
      })

      this.post('/rest/upgrade', function (_schema, _request) {
        state.systemUpgradeSteps = ['platform', 'platform', 'installer', 'installer', 'os', 'os']
        return new Response(200, {}, { success: true, data: 'submitted' })
      })

      this.get('/rest/upgrade', function (_schema, _request) {
        if (state.systemUpgradeSteps.length > 0) {
          return new Response(200, {}, { success: true, data: { running: true, step: state.systemUpgradeSteps.shift() } })
        }
        return new Response(200, {}, { success: true, data: { running: false } })
      })

      this.post('/rest/installer/upgrade', function (_schema, _request) {
        state.installerUpgradeCounter = 4
        return new Response(200, {}, { success: true })
      })

      this.get('/rest/network/interfaces', function (_schema, _request) {
        return new Response(200, {}, networkInterfaces)
      })

      this.get('/rest/access', function (_schema, _request) {
        return new Response(200, {}, accessData)
      })

      this.post('/rest/access', function (_schema, request) {
        const attrs = JSON.parse(request.requestBody)
        accessData.data = attrs
        state.accessSuccess = !state.accessSuccess
        const data = Object.assign({}, attrs)
        if (!state.accessSuccess) {
          data.warning = 'ipv6NotReachable'
        }
        return new Response(200, {}, { success: true, data: data })
      })
      storageRoutes.call(this)
      this.get('/rest/storage/boot/disk', function (_schema, _request) {
        return new Response(200, {}, bootDiskData)
      })
      this.get('/rest/storage/space', function (_schema, _request) {
        const low = state.diskSpaceLow
        return new Response(200, {}, {
          success: true,
          data: {
            low: low,
            mounts: [
              { kind: 'system', path: '/', total_kb: 15 * 1024 * 1024, free_kb: low ? 855 * 1024 : 8 * 1024 * 1024, low: low },
              { kind: 'data', path: '/data', total_kb: 900 * 1024 * 1024, free_kb: 400 * 1024 * 1024, low: false }
            ]
          }
        })
      })
      this.post('/rest/storage/activate/partition', function (_schema, _request) {
        if (state.diskActionSuccess) {
          return new Response(200, {}, disksData)
        } else {
          return new Response(200, {}, disksDataError)
        }
      })
      this.post('/rest/storage/activate/disk', function (_schema, _request) {
        if (state.diskActionSuccess) {
          return new Response(200, {}, disksData)
        } else {
          return new Response(200, {}, disksDataError)
        }
      })
      this.post('/rest/storage/deactivate', function (_schema, _request) {
        if (state.diskActionSuccess) {
          return new Response(200, {}, disksData)
        } else {
          return new Response(200, {}, disksDataError)
        }
      })
      this.post('/rest/storage/boot_extend', function (_schema, _request) {
        bootDiskData.data.extendable = !bootDiskData.data.extendable
        return new Response(200, {}, { success: true })
      })
      this.get('/rest/storage/error/last', function (_schema, _request) {
        if (state.diskLastError) {
          return new Response(500, {}, { success: false, message: 'Disk format error' })
        } else {
          return new Response(200, {}, { success: true, data: 'OK' })
        }
      })
      this.post('/rest/storage/error/clear', function (_schema, _request) {
        state.diskLastError = false
        return new Response(200, {}, { success: true })
      })

      this.get('/rest/settings/boot_extend_status', function (_schema, _request) {
        return new Response(200, {}, { success: true, is_running: false })
      })

      this.get('/rest/settings/disk_format_status', function (_schema, _request) {
        return new Response(200, {}, { success: true, is_running: false })
      })
      this.post('/rest/logs/send', function (_schema, _request) {
        // return new Response(200, {}, { success: true })
        return new Response(400, {}, { message: 'Cannot send logs' })
      })
      this.post('/rest/activate/managed', function (_schema, request) {
        const attrs = JSON.parse(request.requestBody)
        const errors = validateDeviceCredentials(attrs.device_username, attrs.device_password)
        if (errors.length > 0) {
          return new Response(500, {}, { success: false, parameters_messages: errors })
        }
        if (attrs.timezone) {
          timezone = attrs.timezone
        }
        state.activated = true
        console.debug('activated: ' + state.activated)
        return new Response(200, {}, { success: true })
      })
      this.post('/rest/redirect/domain/availability', function (_schema, request) {
        const attrs = JSON.parse(request.requestBody)
        if (attrs.email.startsWith('error')) {
          return new Response(400, {}, {
            success: false,
            message: 'authentication failed'
          })
        } else if (attrs.domain.startsWith('1')) {
          return new Response(400, {}, {
            success: false,
            parameters_messages: [
              { parameter: 'redirect_password', messages: ['wrong password'] },
              { parameter: 'domain', messages: ['domain is already taken'] }
            ]
          })
        } else {
          return new Response(200, {}, {
            success: true
          })
        }
      })
      this.get('/rest/redirect_info', function (_schema, _request) {
        if (state.activated) {
          return new Response(502, {}, { message: 'Device is activated' })
        } else {
          return new Response(200, {}, { success: true, data: { domain: domain } })
        }
      })
      this.get('/rest/certificate', function (_schema, _request) {
        const info = {
          is_valid: true,
          is_real: false,
          valid_for_days: 10
        }
        return new Response(200, {}, { success: true, data: info })
      })
      this.get('/rest/certificate/log', function (_schema, _request) {
        const logs = [
          'Dec 15 08:42:36 syncloud platform.backend[26230]: cert/fake.go:51 output: {"category": "certificate"}',
          'Dec 15 08:42:36 syncloud platform.backend[26230]: cert/fake.go:51 output: ----- {"category": "certificate"}',
          "Dec 15 08:42:36 syncloud platform.backend[26230]: cert/fake.go:51 output: writing new private key to '/var/snap/platform/current/syncloud.key' {\"category\": \"certificate\"}",
          'Dec 15 08:42:36 syncloud platform.backend[26230]: cert/fake.go:51 output: .............................+++++ {"category": "certificate"}',
          'Dec 15 08:42:36 syncloud platform.backend[26230]: cert/fake.go:51 output: .........................................................+++++ {"category": "certificate"}',
          'Dec 15 08:42:36 syncloud platform.backend[26230]: cert/fake.go:51 output: Generating a RSA private key {"category": "certificate"}',
          'Dec 15 08:42:35 syncloud platform.backend[26230]: cert/fake.go:35 generating self signed certificate {"category": "certificate"}',
          'Dec 15 08:42:35 syncloud platform.backend[26230]: cert/generator.go:75 unable to generate certificate: acme: error: 429 :: POST :: https://acme-v02.api.letsencrypt.org/acme/new-acct :: urn:ietf:params:acme:error:rateLimited :: Error creating new account :: too many registrations for this IP: see https://letsencrypt.org/docs/rate-limits/ {"category": "certificate"}'
        ]
        return new Response(200, {}, { success: true, data: logs })
      })
      this.get('/rest/proxy_custom/list', function (_schema, _request) {
        return new Response(200, {}, { success: true, data: customProxies })
      })
      this.post('/rest/proxy_custom/add', function (_schema, request) {
        const attrs = JSON.parse(request.requestBody)
        customProxies.push({ name: attrs.name, host: attrs.host, port: attrs.port, https: !!attrs.https })
        return new Response(200, {}, { success: true })
      })
      this.post('/rest/proxy_custom/remove', function (_schema, request) {
        const attrs = JSON.parse(request.requestBody)
        customProxies = customProxies.filter(p => p.name !== attrs.name)
        return new Response(200, {}, { success: true })
      })
      this.get('/rest/users', function (_schema, _request) {
        return new Response(200, {}, { success: true, data: stubUsers })
      })
      this.post('/rest/users/add', function (_schema, request) {
        const attrs = JSON.parse(request.requestBody)
        if (!attrs.username || !attrs.username.trim()) {
          return new Response(400, {}, { success: false, message: 'username is required' })
        }
        if (weakPassword(attrs.password)) {
          return new Response(400, {}, { success: false, message: 'password too weak' })
        }
        const email = (attrs.email && attrs.email.trim()) ? attrs.email.trim() : attrs.username + '@' + window.location.hostname
        stubUsers.push({ username: attrs.username, email: email, admin: !!attrs.admin, groups: [] })
        syncGroupMembers()
        return new Response(200, {}, { success: true })
      })
      this.post('/rest/users/remove', function (_schema, request) {
        const attrs = JSON.parse(request.requestBody)
        stubUsers = stubUsers.filter(u => u.username !== attrs.username)
        syncGroupMembers()
        return new Response(200, {}, { success: true })
      })
      this.post('/rest/users/email', function (_schema, request) {
        const attrs = JSON.parse(request.requestBody)
        const user = stubUsers.find(u => u.username === attrs.username)
        if (user) {
          user.email = (attrs.email && attrs.email.trim()) ? attrs.email.trim() : attrs.username + '@' + window.location.hostname
        }
        return new Response(200, {}, { success: true })
      })
      this.post('/rest/users/password', function (_schema, request) {
        const attrs = JSON.parse(request.requestBody)
        if (weakPassword(attrs.password)) {
          return new Response(400, {}, { success: false, message: 'password too weak' })
        }
        return new Response(200, {}, { success: true })
      })
      this.post('/rest/users/admin', function (_schema, request) {
        const attrs = JSON.parse(request.requestBody)
        const admins = stubUsers.filter(u => u.admin).map(u => u.username)
        if (!attrs.admin && admins.length <= 1 && admins.includes(attrs.username)) {
          return new Response(500, {}, { success: false, message: 'cannot remove the last admin' })
        }
        const user = stubUsers.find(u => u.username === attrs.username)
        if (user) {
          user.admin = !!attrs.admin
        }
        syncGroupMembers()
        return new Response(200, {}, { success: true })
      })
      this.get('/rest/passkeys', function (_schema, _request) {
        return new Response(200, {}, { success: true, data: passkeysOf(state.credentials.username) })
      })
      this.post('/rest/passkeys/remove', function (_schema, request) {
        const attrs = JSON.parse(request.requestBody)
        removePasskey(state.credentials.username, attrs.id)
        return new Response(200, {}, { success: true })
      })
      this.post('/rest/passkeys/reset', function (_schema, _request) {
        stubPasskeys[state.credentials.username] = []
        return new Response(200, {}, { success: true })
      })
      this.get('/rest/users/passkeys', function (_schema, request) {
        return new Response(200, {}, { success: true, data: passkeysOf(request.queryParams.username) })
      })
      this.post('/rest/users/passkeys/remove', function (_schema, request) {
        const attrs = JSON.parse(request.requestBody)
        removePasskey(attrs.username, attrs.id)
        return new Response(200, {}, { success: true })
      })
      this.post('/rest/users/passkeys/reset', function (_schema, request) {
        const attrs = JSON.parse(request.requestBody)
        stubPasskeys[attrs.username] = []
        return new Response(200, {}, { success: true })
      })
      this.get('/rest/groups', function (_schema, _request) {
        return new Response(200, {}, { success: true, data: stubGroups })
      })
      this.post('/rest/groups/add', function (_schema, request) {
        const attrs = JSON.parse(request.requestBody)
        if (!stubGroups.find(g => g.name === attrs.name)) {
          stubGroups.push({ name: attrs.name, members: [] })
        }
        return new Response(200, {}, { success: true })
      })
      this.post('/rest/groups/remove', function (_schema, request) {
        const attrs = JSON.parse(request.requestBody)
        if (attrs.name === 'syncloud') {
          return new Response(500, {}, { success: false, message: 'cannot remove admin group' })
        }
        stubGroups = stubGroups.filter(g => g.name !== attrs.name)
        stubUsers.forEach(u => { u.groups = u.groups.filter(g => g !== attrs.name) })
        return new Response(200, {}, { success: true })
      })
      this.post('/rest/groups/member/add', function (_schema, request) {
        const attrs = JSON.parse(request.requestBody)
        const user = stubUsers.find(u => u.username === attrs.username)
        if (user && !user.groups.includes(attrs.group)) {
          user.groups.push(attrs.group)
        }
        syncGroupMembers()
        return new Response(200, {}, { success: true })
      })
      this.post('/rest/groups/member/remove', function (_schema, request) {
        const attrs = JSON.parse(request.requestBody)
        const user = stubUsers.find(u => u.username === attrs.username)
        if (user) {
          user.groups = user.groups.filter(g => g !== attrs.group)
        }
        syncGroupMembers()
        return new Response(200, {}, { success: true })
      })
      this.get('/rest/timezone', function (_schema, _request) {
        return new Response(200, {}, { success: true, data: { timezone: timezone } })
      })
      this.post('/rest/timezone', function (_schema, request) {
        const attrs = JSON.parse(request.requestBody)
        timezone = attrs.timezone
        return new Response(200, {}, { success: true, data: 'OK' })
      })
      this.get('/rest/time', function (_schema, _request) {
        return new Response(200, {}, { success: true, data: { timezone: timezone, time: new Date().toISOString() } })
      })
      this.get('/rest/logs', function (_schema, _request) {
        const logs = [
          'Dec 15 08:42:36 syncloud platform.backend[26230]: cert/fake.go:51 output: {"category": "certificate"}',
          'Dec 15 08:42:36 syncloud platform.backend[26230]: cert/fake.go:51 output: ----- {"category": "certificate"}',
          "Dec 15 08:42:36 syncloud platform.backend[26230]: cert/fake.go:51 output: writing new private key to '/var/snap/platform/current/syncloud.key' {\"category\": \"certificate\"}",
          'Dec 15 08:42:36 syncloud platform.backend[26230]: cert/fake.go:51 output: .............................+++++ {"category": "certificate"}',
          'Dec 15 08:42:36 syncloud platform.backend[26230]: cert/fake.go:51 output: .........................................................+++++ {"category": "certificate"}',
          'Dec 15 08:42:36 syncloud platform.backend[26230]: cert/fake.go:51 output: Generating a RSA private key {"category": "certificate"}',
          'Dec 15 08:42:35 syncloud platform.backend[26230]: cert/fake.go:35 generating self signed certificate {"category": "certificate"}',
          'Dec 15 08:42:35 syncloud platform.backend[26230]: cert/generator.go:75 unable to generate certificate: acme: error: 429 :: POST :: https://acme-v02.api.letsencrypt.org/acme/new-acct :: urn:ietf:params:acme:error:rateLimited :: Error creating new account :: too many registrations for this IP: see https://letsencrypt.org/docs/rate-limits/ {"category": "certificate"}'
        ]
        return new Response(200, {}, { success: true, data: logs })
      })
      const stubHealth = {
        tick: 0,
        cpu: { user: 1000000, nice: 100, system: 200000, idle: 5000000, iowait: 30000, irq: 0, softirq: 10000, steal: 0 },
        swapIn: 4000000,
        swapOut: 5000000,
        net: [
          { name: 'eth0', rx_bytes: 50000000, tx_bytes: 20000000 },
          { name: 'wlan0', rx_bytes: 1000000, tx_bytes: 500000 }
        ],
        disks: [
          { name: 'sda', reads_total: 100000, sectors_read: 800000000, writes_total: 50000, sectors_written: 200000000 },
          { name: 'mmcblk0', reads_total: 500000, sectors_read: 4000000000, writes_total: 200000, sectors_written: 1500000000 }
        ]
      }
      this.get('/rest/health/metrics', function (_schema, _request) {
        stubHealth.tick++
        // simulate variable CPU activity (sine-ish pattern)
        const busyMs = Math.round(800 + 600 * Math.sin(stubHealth.tick / 8))
        stubHealth.cpu.user += busyMs * 0.6
        stubHealth.cpu.system += busyMs * 0.3
        stubHealth.cpu.iowait += busyMs * 0.1
        stubHealth.cpu.idle += 2000 - busyMs
        stubHealth.net.forEach((n, i) => {
          n.rx_bytes += Math.round(50000 + 200000 * Math.random()) * (i === 0 ? 1 : 0.05)
          n.tx_bytes += Math.round(20000 + 100000 * Math.random()) * (i === 0 ? 1 : 0.05)
        })
        stubHealth.disks.forEach(d => {
          d.sectors_read += Math.round(500 + 8000 * Math.random())
          d.sectors_written += Math.round(200 + 4000 * Math.random())
        })
        const memUsed = 1500000 + Math.round(800000 * Math.sin(stubHealth.tick / 12))
        const swapPages = Math.max(0, Math.round(400 * Math.sin(stubHealth.tick / 9)))
        stubHealth.swapIn += swapPages
        stubHealth.swapOut += Math.round(swapPages / 2)
        const data = {
          cpu: { ...stubHealth.cpu },
          memory: {
            total_kb: 3789348,
            available_kb: 3789348 - memUsed,
            free_kb: 200000,
            buffers_kb: 50000,
            cached_kb: 900000,
            swap_total_kb: 2097148,
            swap_free_kb: 2097148 - 600000 - Math.round(300000 * Math.sin(stubHealth.tick / 7)),
            swap_in_pages: stubHealth.swapIn,
            swap_out_pages: stubHealth.swapOut
          },
          disks: stubHealth.disks.map(d => ({ ...d })),
          mounts: [
            { path: '/', total_kb: 30 * 1024 * 1024, used_kb: 24 * 1024 * 1024 },
            { path: '/opt/disk/external', total_kb: 1.9 * 1024 * 1024 * 1024, used_kb: 0.235 * 1024 * 1024 * 1024 }
          ],
          net: stubHealth.net.map(n => ({ ...n }))
        }
        return new Response(200, {}, { success: true, data })
      })
      this.get('/rest/health/events', function (_schema, _request) {
        const now = Date.now()
        const events = [
          { time: new Date(now - 30 * 1000).toISOString(), kind: 'victim_sigterm', pid: 3325956, comm: 'python3', rss_kb: 1943228, cgroup: '0::/user.slice/user-0.slice/session-61617.scope' },
          { time: new Date(now - 30 * 1000 - 1500).toISOString(), kind: 'pressure_detected', avail_ratio: 0.058 },
          { time: new Date(now - 17 * 60 * 1000).toISOString(), kind: 'victim_sigkill', pid: 4421, comm: 'photoprism', rss_kb: 1102456, cgroup: '0::/system.slice/snap.photoprism.web.service' },
          { time: new Date(now - 17 * 60 * 1000 - 4500).toISOString(), kind: 'victim_sigterm', pid: 4421, comm: 'photoprism', rss_kb: 1102456, cgroup: '0::/system.slice/snap.photoprism.web.service' },
          { time: new Date(now - 17 * 60 * 1000 - 6500).toISOString(), kind: 'pressure_detected', avail_ratio: 0.041, psi_avg10: 62.4 },
          { time: new Date(now - 3 * 3600 * 1000).toISOString(), kind: 'swapoff_file', path: '/swapfile' },
          { time: new Date(now - 3 * 3600 * 1000 - 200).toISOString(), kind: 'zram_enabled', size_bytes: 1939916800 }
        ]
        return new Response(200, {}, { success: true, data: events })
      })
    }
  })
}
