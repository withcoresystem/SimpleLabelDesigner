import { mount } from 'svelte'
import App from './App.svelte'
import './fonts.css'
import './app.css'
import { applyThemeProfile, loadThemeProfile } from './lib/themes'

applyThemeProfile(loadThemeProfile())

const app = mount(App, { target: document.getElementById('app')! })

const UPDATE_READY_EVENT = 'sld:update-ready'
const BASE_URL = ((import.meta as unknown as { env?: { BASE_URL?: string } }).env?.BASE_URL || '/').replace(/\/?$/, '/')

if ('serviceWorker' in navigator) {
  const announce = (worker: ServiceWorker) => {
    ;(window as unknown as { __sldUpdateWorker?: ServiceWorker }).__sldUpdateWorker = worker
    window.dispatchEvent(new CustomEvent(UPDATE_READY_EVENT, { detail: { worker } }))
  }
  navigator.serviceWorker
    .register(`${BASE_URL}sw.js`, { scope: BASE_URL, updateViaCache: 'none' })
    .then((registration) => {
      if (registration.waiting && navigator.serviceWorker.controller) announce(registration.waiting)
      registration.addEventListener('updatefound', () => {
        const worker = registration.installing
        if (!worker) return
        worker.addEventListener('statechange', () => {
          if (worker.state === 'installed' && navigator.serviceWorker.controller) announce(worker)
        })
      })
      void registration.update()
      window.setInterval(() => { void registration.update() }, 30 * 60 * 1000)
      document.addEventListener('visibilitychange', () => {
        if (document.visibilityState === 'visible') void registration.update()
      })
    })
    .catch((error) => console.warn('service worker registration failed', error))
}

export default app
