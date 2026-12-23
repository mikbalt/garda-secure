import React from 'react'
import ReactDOM from 'react-dom/client'
import { I18nProvider } from '../i18n/I18nProvider'
import { initTheme } from '../lib/theme'
import { parseCode } from './code'
import { Jaga, PairPage } from './JagaApp'
import '../index.css'

initTheme()

// nginx serves this entry for /pair/* and /jaga/* (D-196).
const pair = /^\/pair\/([^/]+)\/?$/.exec(window.location.pathname)

ReactDOM.createRoot(document.getElementById('root')!).render(
  <React.StrictMode>
    <I18nProvider>{pair ? <PairPage code={parseCode(decodeURIComponent(pair[1]))} /> : <Jaga />}</I18nProvider>
  </React.StrictMode>
)
