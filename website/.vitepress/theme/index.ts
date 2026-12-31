import type { Theme } from 'vitepress'
import DefaultTheme from 'vitepress/theme'
import RihhaDemo from './components/RihhaDemo.vue'
import DownloadTabs from './components/DownloadTabs.vue'
import Layout from './Layout.vue'
import './index.css'

export default {
  extends: DefaultTheme,
  Layout,
  enhanceApp({ app }) {
    app.component('RihhaDemo', RihhaDemo)
    app.component('DownloadTabs', DownloadTabs)
  },
} satisfies Theme
