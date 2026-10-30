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

// Show a scrollbar only while its element is scrolling (see style.css).
const scrollTimers = new WeakMap<Element, number>();
document.addEventListener(
  "scroll",
  (e) => {
    const el = e.target instanceof Element ? e.target : document.documentElement;
    el.setAttribute("data-scrolling", "");
    clearTimeout(scrollTimers.get(el));
    scrollTimers.set(el, window.setTimeout(() => el.removeAttribute("data-scrolling"), 800));
  },
  true,
);
