import { createApp } from 'vue'
import App from './App.vue'
import { hydratePrefs } from './utils/prefs'
import './styles/theme.css'
import 'element-plus/theme-chalk/dark/css-vars.css'

// 先恢复本机保存的界面偏好，再挂载组件，保证侧栏高度等初始化读取即为已保存值
hydratePrefs().finally(() => {
  createApp(App).mount('#app')
})
