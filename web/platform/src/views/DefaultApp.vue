<template>
  <div class="sc-page">
    <div class="sc-card" id="block1">
      <h1 class="sc-title" data-testid="defaultapp-title">{{ $t('defaultApp.title') }}</h1>
      <div :style="{ visibility: visibility }">
        <p class="detail-desc">{{ $t('defaultApp.description') }}</p>
        <a :href="url" target="_blank" class="sc-link default-app-address" data-testid="defaultapp-url">{{ url }}</a>

        <div class="default-app-list" role="radiogroup">
          <button type="button" role="radio" class="default-app-option" :aria-checked="selected === ''"
                  data-testid="defaultapp-option-none" @click="select('')">
            <i class="material-icons default-app-radio">{{ selected === '' ? 'radio_button_checked' : 'radio_button_unchecked' }}</i>
            <i class="material-icons default-app-icon default-app-none">block</i>
            <span class="default-app-name">{{ $t('defaultApp.none') }}</span>
          </button>
          <button v-for="app in apps" :key="app.id" type="button" role="radio" class="default-app-option"
                  :aria-checked="selected === app.id" :data-testid="'defaultapp-option-' + app.id" @click="select(app.id)">
            <i class="material-icons default-app-radio">{{ selected === app.id ? 'radio_button_checked' : 'radio_button_unchecked' }}</i>
            <img :src="app.icon" class="default-app-icon" :alt="app.name" @error="(e) => e.target.src = defaultIcon">
            <span class="default-app-name">{{ app.name }}</span>
          </button>
        </div>
      </div>
    </div>
  </div>
  <Error ref="error"/>
</template>

<script>
import Error from '../components/Error.vue'
import axios from 'axios'
import Loading from '../util/loading'

export default {
  name: 'DefaultApp',
  data () {
    return {
      apps: [],
      selected: '',
      url: '',
      defaultIcon: '/images/default-app.svg',
      visibility: 'hidden',
      loading: undefined
    }
  },
  components: {
    Error
  },
  mounted () {
    this.progressShow()
    this.reload()
  },
  methods: {
    progressShow () {
      this.loading = Loading.service({ lock: true, text: this.$t('common.loading'), background: 'rgba(0, 0, 0, 0.7)' })
    },
    progressHide () {
      this.visibility = 'visible'
      this.loading.close()
    },
    reload () {
      Promise.all([axios.get('/rest/apps/installed'), axios.get('/rest/default_app')])
        .then(([apps, defaultApp]) => {
          this.apps = apps.data.data || []
          this.selected = defaultApp.data.data.app
          this.url = defaultApp.data.data.url
          this.progressHide()
        })
        .catch(e => {
          this.$refs.error.showAxios(e)
          this.progressHide()
        })
    },
    select (app) {
      if (app === this.selected) {
        return
      }
      this.progressShow()
      axios.post('/rest/default_app', { app })
        .then(resp => {
          this.selected = resp.data.data.app
          this.progressHide()
        })
        .catch(e => {
          this.$refs.error.showAxios(e)
          this.progressHide()
        })
    }
  }
}
</script>
<style scoped>
.detail-desc {
  color: var(--sc-muted);
  font-size: 14px;
  margin: 0 0 4px;
  max-width: 460px;
  line-height: 1.5;
}
.default-app-address {
  display: inline-block;
  margin-bottom: 16px;
  font-size: 14px;
  word-break: break-all;
}
.default-app-list {
  display: flex;
  flex-direction: column;
  border: 1px solid var(--sc-border);
  border-radius: 16px;
  background: var(--sc-surface);
  overflow: hidden;
}
.default-app-option {
  display: flex;
  align-items: center;
  gap: 14px;
  width: 100%;
  padding: 14px 18px;
  border: 0;
  border-bottom: 1px solid var(--sc-border);
  background: transparent;
  color: var(--sc-ink);
  font: inherit;
  text-align: left;
  cursor: pointer;
}
.default-app-option:last-child {
  border-bottom: 0;
}
.default-app-option[aria-checked="true"] .default-app-radio {
  color: #2faa5d;
}
.default-app-radio {
  color: var(--sc-muted);
}
.default-app-icon {
  width: 40px;
  height: 40px;
  border-radius: 10px;
  object-fit: contain;
}
.default-app-none {
  font-size: 32px;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  color: var(--sc-muted);
}
.default-app-name {
  font-size: 16px;
  font-weight: 600;
}
</style>
