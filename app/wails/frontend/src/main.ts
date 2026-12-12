import { mount } from 'svelte'
import './app.css'
import App from './App.svelte'
import { UI } from './lib/api'
import { guardLinks } from './lib/guard'

guardLinks((href) => UI.OpenURL(href))

mount(App, { target: document.getElementById('app')! })
