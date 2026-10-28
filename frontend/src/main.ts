import {createApp} from 'vue'
import App from './App.vue'
import {vColWidths} from './columns'
import {initI18n} from './i18n'
import './style.css'
import './refTab.css'

initI18n().finally(() => createApp(App).directive('colWidths', vColWidths).mount('#app'))
