import { mount } from 'svelte'
import './app.css'
import App from './App.svelte'
import { UI } from './lib/api'
import { guardLinks } from './lib/guard'
import { startLang } from './lib/i18n.svelte'

guardLinks((href) => UI.OpenURL(href))
startLang()

mount(App, { target: document.getElementById('app')! })
