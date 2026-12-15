import { enableLegacyFrame, useAuthStore } from './stores/auth'
import type { LoginResult } from './types'

const entry = '/auth/apeiron'
const launch = /^[a-f\d]{8}-(?:[a-f\d]{4}-){3}[a-f\d]{12}$/i
const api = '/prod-api/system/auth/vasi'
type Settings = { embed_app: string; embed_origins: string[] }
type Embed = {
  parent_origin: string; parent_path: string; presentation: string
  launch_id: string; intent: string; return_path: string | null
}
type Start = {status: string; code?: string; authorization_url?: string; launch_id?: string; session?: LoginResult}

function exact(obj: unknown, keys: string[]): boolean {
  return !!obj && typeof obj === 'object' && Object.keys(obj).length === keys.length &&
    keys.every(k => Object.hasOwn(obj, k))
}

function decode(value: string | null) {
  if (!value || value.length > 12000 || !/^[\w-]+$/.test(value)) throw Error()
  const binary = atob(value.replace(/-/g, '+').replace(/_/g, '/'))
  return JSON.parse(new TextDecoder('utf-8', { fatal: true }).decode(Uint8Array.from(binary, c => c.charCodeAt(0))))
}

async function start(expected_identity: unknown, embed: Embed): Promise<Start> {
  const res = await fetch(api + '/embed/start', {
    method: 'POST', headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ expected_identity, embed }), redirect: 'error',
  })
  if (!res.ok) throw Error()
  return res.json()
}

// Run before mounting React. Do not render the standalone user's cached account
// in the frame, even briefly. The frame keeps its own session in memory only.
export async function connectApeiron(mount: () => void) {
  const fragment = new URLSearchParams(location.hash.slice(1))
  const query = new URLSearchParams(location.search)
  const response = await fetch(api + '/config', { cache: 'no-store' })
  const { embed_app: app, embed_origins: origins }: Settings = (await response.json()).data
  if (!app || !origins?.length) {
    if (app || location.pathname === entry) throw Error()
    enableLegacyFrame()
    mount()
    return
  }
  history.replaceState(null, '', entry)
  if (window.parent === window) {
    const resume = decode(fragment.get('apeiron_resume'))
    const identity = decode(fragment.get('apeiron_context'))
    if (fragment.size !== 2 || resume.app !== app || !origins.includes(resume.parent_origin) ||
        resume.presentation !== 'top_level' || resume.intent !== 'reconnect') throw Error()
    delete resume.app
    const result = await start(identity, resume)
    if (result.status !== 'authorize' || !result.authorization_url) throw Error()
    location.replace(result.authorization_url)
    return
  }
  const id = query.get('launch_id')
  if (id && !launch.test(id)) throw Error()
  const hello = () => origins.forEach(origin => window.parent.postMessage(
    { type: 'apeiron:app-hello', app, v: 1, ...(id ? { launch_id: id } : {}) }, origin))
  const timer = window.setInterval(hello, 1000)
  function stop() {
    clearInterval(timer)
    window.removeEventListener('message', receive)
  }
  function receive(event: MessageEvent) {
    const m = event.data
    if (event.source !== window.parent || !origins.includes(event.origin) ||
        !exact(m, ['type', 'app', 'v', 'expected_identity', 'embed', 'silent_attempted']) ||
        m.type !== 'apeiron:app-init' || m.app !== app || m.v !== 1 || typeof m.silent_attempted !== 'boolean' ||
        !exact(m.expected_identity, ['iss','tenant','sub','v']) || m.expected_identity.v !== 1 ||
        !exact(m.embed, ['presentation','intent','parent_origin','parent_path','launch_id','return_path'])) return
    const embed: Embed = m.embed
    if (embed.presentation !== 'embedded' || embed.intent !== 'open' || embed.parent_origin !== event.origin ||
        !launch.test(embed.launch_id) || (id && id !== embed.launch_id)) return
    stop()
    const send = (type: string, data: object) => window.parent.postMessage(
      { type: 'apeiron:app-' + type, app, v: 1, launch_id: embed.launch_id, ...data }, event.origin)
    const fail = (raw?: string | null) => {
      const code = raw && /^[A-Z0-9_]{1,64}$/.test(raw) ? raw : 'OIDC_LOGIN_FAILED'
      const state = code === 'APP_INTERACTION_REQUIRED' ? 'auth_required'
        : code === 'APP_ACCESS_DENIED' ? 'forbidden' : 'failed'
      send('status', { state, code })
    }
    if (id && query.has('error')) return fail(query.get('error'))
    void start(m.expected_identity, embed).then(result => {
      if (result.status === 'authorize' && result.authorization_url) {
        if (m.silent_attempted) return fail('APP_INTERACTION_REQUIRED')
        send('status', { state: 'authorizing' })
        location.replace(result.authorization_url)
        return
      }
      if (result.status !== 'ready' || result.launch_id !== embed.launch_id || !result.session) return fail(result.code)
      const path = embed.return_path
      history.replaceState(null, '', path && /^\/oa\/[a-zA-Z0-9/_-]+$/.test(path) ? path : '/oa/expense')
      useAuthStore.setState({ accessToken: result.session.access_token, refreshToken: '',
        accessExpire: result.session.access_expire, profile: null, permissions: [], menus: [], userLoaded: false })
      mount()
      send('status', { state: 'ready' })
      let last = ''
      let dirty = false
      const report = () => {
        if (last === location.pathname) return
        last = location.pathname
        send('location', { path: last })
      }
      report()
      send('dirty', { dirty })
      document.addEventListener('input', e => {
        if (!dirty && e.target instanceof Element && e.target.closest('form')) {
          dirty = true
          send('dirty', { dirty })
        }
      })
      window.setInterval(() => {
        report()
        if (dirty && !document.querySelector('.ant-modal form, .ant-drawer form, form:focus-within')) {
          dirty = false
          send('dirty', { dirty })
        }
      }, 500)
    }).catch(() => fail('IDENTITY_PROVIDER_UNAVAILABLE'))
  }
  window.addEventListener('message', receive)
  window.setTimeout(stop, 20000)
  hello()
}
