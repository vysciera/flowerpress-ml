import { createApp } from 'vue'
import './styles.css'

const root = document.getElementById('app')

function renderBootFailure(error) {
  const message = error instanceof Error ? error.message : String(error || 'unknown frontend error')
  console.error('Flowerpress frontend boot failed', error)
  if (!root) return
  root.innerHTML = ''
  const section = document.createElement('section')
  section.setAttribute('role', 'alert')
  section.style.cssText = 'box-sizing:border-box;width:min(960px,calc(100% - 40px));margin:40px auto;padding:24px;border:1px solid #c00;font:16px/1.5 monospace;color:#900;background:#fff'
  const heading = document.createElement('h1')
  heading.textContent = 'flowerpress frontend failed to boot/'
  heading.style.cssText = 'margin:0 0 16px;font-size:24px'
  const detail = document.createElement('pre')
  detail.textContent = message
  detail.style.cssText = 'margin:0;white-space:pre-wrap;overflow-wrap:anywhere'
  section.append(heading, detail)
  root.append(section)
}

async function boot() {
  try {
    const [{ default: App }, { installHouseHighlighting }] = await Promise.all([
      import('./App.vue'),
      import('./lib/house.js'),
    ])
    if (!root) throw new Error('missing #app mount element')
    createApp(App).mount(root)
    document.documentElement.dataset.flowerpressMounted = 'true'
    installHouseHighlighting(document.body)
  } catch (error) {
    renderBootFailure(error)
  }
}

void boot()
