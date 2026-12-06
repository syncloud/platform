<template>

  <div class="sc-page">
    <div class="sc-card" id="block1">
      <h1 class="sc-title">{{ $t('updates.title') }}</h1>
      <div id="block_updates">
        <div class="setline update-line">
          <span class="sc-row-label">{{ $t('updates.check') }}</span>
          <s-button id="btn_check_updates" type="primary" :disabled="progress" @click="check">{{ $t('updates.checkButton') }}</s-button>
        </div>

        <div class="setline update-line">
          <span class="sc-row-label">{{ $t('updates.system') }} <span id="txt_platform_version">{{ platformVersion }}</span></span>
          <span class="update-available" data-testid="updates-platform-available" v-if="platformAvailable">{{ $t('updates.available', { version: platformVersionAvailable }) }}</span>
        </div>

        <div class="setline update-line">
          <span class="sc-row-label">{{ $t('updates.installer') }} <span id="txt_installer_version">{{ installerVersion }}</span></span>
          <span class="update-available" data-testid="updates-installer-available" v-if="installerAvailable">{{ $t('updates.available', { version: installerVersionAvailable }) }}</span>
        </div>

        <div class="setline update-line" v-if="os">
          <span class="sc-row-label">{{ $t('updates.os') }} <span data-testid="updates-os-name">{{ os.release.pretty_name }}</span></span>
        </div>
        <div class="setline" v-if="os && os.upgrading">
          <span class="sc-row-label" data-testid="updates-os-upgrading">{{ $t('updates.osUpgrading', { target: os.target_name }) }}</span>
        </div>
        <div class="setline" v-else-if="os && os.reboot_pending">
          <span class="sc-row-label" data-testid="updates-os-reboot">{{ $t('updates.osRebootPending') }}</span>
        </div>
        <div class="setline" v-else-if="os && os.target && os.allowed">
          <span class="sc-row-label" data-testid="updates-os-upgrade">{{ $t('updates.osUpgradeAvailable', { target: os.target_name }) }}</span>
        </div>
        <div class="setline" v-else-if="os && os.target">
          <span class="sc-row-label" data-testid="updates-os-not-yet">{{ $t('updates.osUpgradeNotYet', { target: os.target_name }) }}</span>
        </div>

        <div class="setline update-line update-action" v-if="progress || anyAvailable">
          <div class="update-progress" data-testid="updates-progress" v-if="progress">
            <span class="update-progress-summary" data-testid="updates-progress-summary">{{ summary }}</span>
            <s-progress :percentage="20" :indeterminate="true" :show-text="false" :stroke-width="6" />
          </div>
          <s-button v-else data-testid="updates-upgrade" type="success" @click="upgrade">{{ $t('updates.upgrade') }}</s-button>
        </div>
      </div>
    </div>
  </div>

  <Error ref="error"/>

</template>

<script>
import axios from 'axios'
import * as Common from '../js/common.js'
import Error from '../components/Error.vue'
import Loading from '../util/loading'

const UPGRADE_URL = '/rest/upgrade'

export default {
  name: 'Updates',
  components: {
    Error
  },
  data () {
    return {
      platformVersion: undefined,
      platformVersionAvailable: undefined,
      installerVersion: undefined,
      installerVersionAvailable: undefined,
      os: undefined,
      progress: false,
      step: undefined,
      loading: undefined
    }
  },
  computed: {
    platformAvailable () {
      return this.platformVersionAvailable !== undefined && this.platformVersion !== this.platformVersionAvailable
    },
    installerAvailable () {
      return this.installerVersionAvailable !== undefined && this.installerVersion !== this.installerVersionAvailable
    },
    osAvailable () {
      return this.os !== undefined && !!this.os.target && this.os.allowed && !this.os.upgrading && !this.os.reboot_pending
    },
    anyAvailable () {
      return this.platformAvailable || this.installerAvailable || this.osAvailable
    },
    summary () {
      if (this.step === 'platform') {
        return this.$t('updates.stepPlatform')
      }
      if (this.step === 'installer') {
        return this.$t('updates.stepInstaller')
      }
      if (this.step === 'os') {
        return this.$t('updates.stepOs')
      }
      return this.$t('updates.upgrading')
    }
  },
  mounted () {
    this.progressShow()
    this.versions(() => this.resume())
  },
  methods: {
    progressShow () {
      this.loading = Loading.service({ lock: true, text: this.$t('common.loading'), background: 'rgba(0, 0, 0, 0.7)' })
    },
    progressHide () {
      if (this.loading) {
        this.loading.close()
      }
    },
    onError (err) {
      this.progress = false
      this.progressHide()
      this.$refs.error.showAxios(err)
    },
    resume () {
      axios.get(UPGRADE_URL)
        .then(resp => {
          if (resp.data.data.running) {
            this.track()
          }
        })
        .catch(() => {})
    },
    track () {
      this.progress = true
      Common.runAfterJobIsComplete(
        setTimeout,
        () => this.finished(),
        this.onError,
        UPGRADE_URL,
        (response) => {
          const progress = response.data.data
          if (progress.error) {
            this.$refs.error.showAxios({ response: { status: 500, data: { message: progress.error } } })
          }
          if (!progress.running) {
            return false
          }
          this.step = progress.step
          return true
        }
      )
    },
    finished () {
      this.progress = false
      this.step = undefined
      this.versions()
    },
    upgrade () {
      this.progress = true
      this.step = undefined
      axios.post(UPGRADE_URL)
        .then((resp) => {
          Common.checkForServiceError(resp.data, this.track, this.onError)
        })
        .catch(this.onError)
    },
    check () {
      this.progressShow()
      this.versions()
    },
    versions (onComplete) {
      Promise.all([
        axios.get('/rest/app', { params: { app_id: 'platform' } }),
        axios.get('/rest/installer/version'),
        axios.get('/rest/os')]
      )
        .then((results) => {
          this.platformVersion = results[0].data.data.installed_version
          this.platformVersionAvailable = results[0].data.data.current_version
          this.installerVersion = results[1].data.data.installed_version
          this.installerVersionAvailable = results[1].data.data.store_version
          this.os = results[2].data.data
          this.progressHide()
          if (onComplete) {
            onComplete()
          }
        })
        .catch(err => {
          this.progressHide()
          this.$refs.error.showAxios(err)
        })
    }
  }
}
</script>
<style scoped>
.update-line {
  display: flex;
  justify-content: space-between;
  align-items: center;
  min-height: 40px;
}
.update-line .el-button {
  min-width: 120px;
}
.update-action {
  justify-content: flex-end;
}
.update-available {
  color: var(--sc-muted);
  font-size: 13px;
}
.update-progress {
  flex: 0 0 auto;
  width: 220px;
}
.update-progress-summary {
  display: block;
  margin-bottom: 4px;
  color: var(--sc-muted);
  font-size: 12px;
  text-align: center;
}
</style>
