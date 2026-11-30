import {createApp} from 'vue'
import App from './App.vue'
import './style.css'
import {initTheme} from './theme'
import {loadExternalLocales} from './i18n/external'

void Promise.all([initTheme(), loadExternalLocales()]).then(() => createApp(App).mount('#app'))
