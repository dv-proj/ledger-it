import {createApp} from 'vue'
import App from './App.vue'
import {vColWidths} from './columns'
import './style.css'
import './refTab.css'

createApp(App).directive('colWidths', vColWidths).mount('#app')
