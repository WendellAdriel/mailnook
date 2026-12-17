import { h } from 'vue'
import DefaultTheme from 'vitepress/theme'
import InstallBox from './components/InstallBox.vue'
import './custom.css'

export default {
  extends: DefaultTheme,
  Layout: () => h(DefaultTheme.Layout, null, {
    'home-hero-actions-after': () => h(InstallBox),
  }),
}
