import { execFileSync, spawn } from 'node:child_process'
import { once } from 'node:events'
import { createHash, X509Certificate } from 'node:crypto'
import { mkdtempSync, readFileSync, rmSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { createServer } from 'vite'
import react from '@vitejs/plugin-react'

const host = 'oa.zhiqi.apeironlab.cn'
const origin = `https://${host}`
const chrome = process.env.CHROME_PATH || '/Applications/Google Chrome.app/Contents/MacOS/Google Chrome'
const session = mkdtempSync(join(tmpdir(), 'oa-dev-'))

async function run() {
  // 每次启动创建独立密钥，只在本次 Chrome 会话中信任该公钥。
  execFileSync('openssl', [
    'req', '-x509', '-newkey', 'ec', '-pkeyopt', 'ec_paramgen_curve:prime256v1',
    '-nodes', '-days', '1', '-subj', `/CN=${host}`, '-addext', `subjectAltName=DNS:${host}`,
    '-keyout', 'key.pem', '-out', 'cert.pem',
  ], { cwd: session })
  const cert = readFileSync(join(session, 'cert.pem'))
  const publicKey = new X509Certificate(cert).publicKey.export({ type: 'spki', format: 'der' })
  const pin = createHash('sha256').update(publicKey).digest('base64')

  const server = await createServer({
    configFile: false,
    optimizeDeps: { include: ['xlsx'] },
    plugins: [react(), {
      name: 'oa-online-dev',
      transformIndexHtml() {
        return [{
          tag: 'div',
          injectTo: 'body',
          attrs: { style: 'position:fixed;bottom:0;right:0;z-index:2147483647;pointer-events:none;background:#9a3412;color:white;font:12px/22px sans-serif;padding:0 8px' },
          children: '本地前端 · 线上数据',
        }]
      },
    }],
    server: {
      host: '127.0.0.1',
      port: 5173,
      https: { cert, key: readFileSync(join(session, 'key.pem')) },
      allowedHosts: [host],
      cors: false,
      hmr: { clientPort: 443 },
      proxy: {
        // 线上网关负责去掉 /prod-api，保留 Keycloak 回调路径和 Cookie。
        '^/(prod-api/|uploads/|api/file/dl(?:$|\\?))': {
          target: origin,
          changeOrigin: true,
          configure(proxy) {
            // 避免代理失败时 Vite 把登录回调参数写入终端。
            proxy.on('error', (_, req) => {
              req.url = req.url?.split('?')[0]
            })
          },
        },
      },
    },
  })

  try {
    await server.listen()
    const { port } = server.httpServer.address()
    console.log(`本地 Vite 端口 ${port}，连接 ${origin}。保存和审批会写入线上。Ctrl+C 退出。`)
    const browser = spawn(chrome, [
      `--user-data-dir=${join(session, 'profile')}`,
      '--no-first-run', '--no-default-browser-check',
      `--host-resolver-rules=MAP ${host}:443 127.0.0.1:${port}`,
      `--proxy-bypass-list=${host}`,
      `--ignore-certificate-errors-spki-list=${pin}`,
      `${origin}/login`,
    ], { stdio: 'ignore' })
    const stop = () => browser.kill('SIGTERM')
    process.once('SIGINT', stop)
    process.once('SIGTERM', stop)
    const [code] = await once(browser, 'exit')
    process.exitCode = code ?? 0
  } finally {
    await server.close()
  }
}

try {
  await run()
} finally {
  rmSync(session, { recursive: true, force: true, maxRetries: 3 })
}
