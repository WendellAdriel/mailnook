import { h } from 'vue'
import DefaultTheme from 'vitepress/theme'
import '@fontsource-variable/jetbrains-mono'
import InstallBox from './components/InstallBox.vue'
import Preview from './components/Preview.vue'
import './custom.css'

export default {
  extends: DefaultTheme,
  Layout: () => h(DefaultTheme.Layout, null, {
    'home-hero-actions-after': () => h(InstallBox),
    'home-features-after': () => h(Preview),
  }),
}
