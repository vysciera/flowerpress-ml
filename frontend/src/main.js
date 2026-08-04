import { createApp } from 'vue'
import App from './App.vue'
import './styles.css'
import { installHouseHighlighting } from './lib/house.js'

createApp(App).mount('#app')
installHouseHighlighting(document.body)
