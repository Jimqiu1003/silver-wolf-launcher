import './app.css'
import App from './App.svelte'
import { applyDisplay, loadPreferences } from './lib/preferences'

applyDisplay(loadPreferences())
const app = new App({ target: document.getElementById('app')! })
export default app
