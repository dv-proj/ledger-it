import {createApp} from 'vue'
import App from './App.vue'
import {initI18n} from './i18n'
import './style.css'

initI18n().finally(() => createApp(App).mount('#app'))
