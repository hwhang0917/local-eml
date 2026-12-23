// Starts a throwaway local-eml server with a seeded mailbox for the layout
// tests. Set LOCAL_EML_BIN to test a binary you already built; otherwise this
// builds one from the repository (the binary embeds web/dist, so run
// `vite build` first, which `npm run test:layout` does).
import { execFileSync, spawn } from 'node:child_process'
import { mkdtempSync, rmSync } from 'node:fs'
import { createServer } from 'node:net'
import { tmpdir } from 'node:os'
import { join, resolve } from 'node:path'
import { documentEmail, imageEmail, seedEmails } from './seed'

function freePort(): Promise<number> {
  return new Promise((ok, fail) => {
    const s = createServer()
    s.on('error', fail)
    s.listen(0, '127.0.0.1', () => {
      const port = (s.address() as { port: number }).port
      s.close(() => ok(port))
    })
  })
}

async function waitFor<T>(what: string, fn: () => Promise<T | undefined>, ms = 30_000): Promise<T> {
  const until = Date.now() + ms
  for (;;) {
    try {
      const v = await fn()
      if (v !== undefined) return v
    } catch {
      // not up yet
    }
    if (Date.now() > until) throw new Error(`timed out waiting for ${what}`)
    await new Promise((r) => setTimeout(r, 200))
  }
}

export default async function globalSetup() {
  const scratch = mkdtempSync(join(tmpdir(), 'local-eml-layout-'))
  const home = join(scratch, 'home')
  let bin = process.env.LOCAL_EML_BIN
  if (!bin) {
    bin = join(scratch, process.platform === 'win32' ? 'local-eml.exe' : 'local-eml')
    execFileSync('go', ['build', '-o', bin, './cmd/local-eml'], { cwd: resolve(__dirname, '../..'), stdio: 'inherit' })
  }
  const env = { ...process.env, HOME: home, USERPROFILE: home, LOCAL_EML_KEYRING: 'off' }
  const port = await freePort()
  const server = spawn(bin, ['serve', '--port', String(port)], { env, stdio: 'ignore' })
  const base = `http://127.0.0.1:${port}`
  await waitFor('server', async () => ((await fetch(`${base}/healthz`)).ok ? true : undefined))
  const token = execFileSync(bin, ['token'], { env }).toString().trim()
  const auth = { Authorization: `Bearer ${token}` }

  const emails = [...seedEmails(), imageEmail(), documentEmail()]
  const form = new FormData()
  for (const e of emails) form.append('file', new Blob([e.body], { type: 'message/rfc822' }), e.name)
  const res = await fetch(`${base}/api/imports`, { method: 'POST', body: form, headers: auth })
  if (!res.ok) throw new Error(`seed import failed: ${res.status} ${await res.text()}`)
  const list = await waitFor('seed import', async () => {
    const r = await (await fetch(`${base}/api/emails?limit=100`, { headers: auth })).json()
    return r.total >= emails.length ? (r.items as { sha256: string; subject: string }[]) : undefined
  })
  // A few stars and read marks so those states show up in the list.
  for (const e of list.slice(0, 4)) await fetch(`${base}/api/emails/${e.sha256}/star`, { method: 'PUT', headers: auth })
  for (const e of list.slice(0, 12)) await fetch(`${base}/api/emails/${e.sha256}/read`, { method: 'PUT', headers: auth })

  process.env.LAYOUT_BASE_URL = base
  process.env.LAYOUT_TOKEN = token
  // An email with an attachment, for the viewer page.
  process.env.LAYOUT_EMAIL = list.find((e) => /Project files/.test(e.subject))?.sha256 ?? list[0].sha256

  // One with image attachments, for the image viewer.
  process.env.LAYOUT_IMAGE_EMAIL = list.find((e) => e.subject === 'Logo files')?.sha256
  // And one with documents, for "Read as text".
  process.env.LAYOUT_DOCUMENT_EMAIL = list.find((e) => e.subject === 'Lease documents')?.sha256

  return async () => {
    server.kill()
    await new Promise((r) => server.once('exit', r))
    rmSync(scratch, { recursive: true, force: true })
  }
}
