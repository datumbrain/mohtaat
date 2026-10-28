import './style.css'
import App from './App.svelte'
import { isMac } from './lib/platform'

// Only macOS draws traffic lights over the top bar; style.css reserves room
// for them under this class.
if (isMac) document.documentElement.classList.add('mac')

const app = new App({
  target: document.getElementById('app')
})

export default app
