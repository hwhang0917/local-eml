#!/usr/bin/env node
// Search-engine pieces of https://local-eml.runfridge.dev/, run by the Pages
// workflow after it has assembled the site:
//
//   node scripts/build-intro.mjs _site
//
// 1. The landing page switches language in the browser, so there was only
//    one URL for four languages. This writes a pre-rendered copy for each
//    language (/ko/, /ja/, /zh/) with translated text, title, description,
//    canonical URL, hreflang links and social cards. The English page at /
//    gets the same head tags.
// 2. It writes /sitemap.xml: the four landing pages plus every page from the
//    VitePress sitemap at /docs/sitemap.xml, all with hreflang links.
//
// The translations come from I18N in docs/intro/app.js, so there is one
// source for the text.
//
//   node scripts/build-intro.mjs --source docs/intro
//
// rewrites the English head block in docs/intro/index.html itself, so the
// file in git matches what is deployed.

import fs from 'node:fs'
import path from 'node:path'
import vm from 'node:vm'

const SITE = 'https://local-eml.runfridge.dev/'
// Landing page language code (app.js) -> URL folder, hreflang, og:locale.
const LOCALES = {
  en: { dir: '', hreflang: 'en', og: 'en_US', docs: 'docs/' },
  ko: { dir: 'ko/', hreflang: 'ko', og: 'ko_KR', docs: 'docs/ko/' },
  ja: { dir: 'ja/', hreflang: 'ja', og: 'ja_JP', docs: 'docs/ja/' },
  'zh-CN': { dir: 'zh/', hreflang: 'zh-CN', og: 'zh_CN', docs: 'docs/zh/' },
}
const START = '<!-- seo:start (written by scripts/build-intro.mjs) -->'
const END = '<!-- seo:end -->'

function loadI18N(appJs) {
  const src = fs.readFileSync(appJs, 'utf8')
  const m = src.match(/const I18N = (\{[\s\S]*?\n  \})\n/)
  if (!m) throw new Error(`I18N not found in ${appJs}`)
  // The texts use REPO and ASSET() from the top of app.js.
  const pre = src.slice(0, src.indexOf('const I18N')).replace(/^[\s\S]*?\(\) => \{/, '')
  return vm.runInNewContext(`${pre}\n;(${m[1]})`)
}

const esc = (s) => s.replace(/&/g, '&amp;').replace(/"/g, '&quot;').replace(/</g, '&lt;').replace(/>/g, '&gt;')

function headBlock(lang, t) {
  const L = LOCALES[lang]
  const url = SITE + L.dir
  const image = `${SITE}img/og/${lang}.jpg`
  const alts = Object.entries(LOCALES).map(
    ([, o]) => `  <link rel="alternate" hreflang="${o.hreflang}" href="${SITE}${o.dir}" />`,
  )
  const ld = {
    '@context': 'https://schema.org',
    '@type': 'SoftwareApplication',
    name: 'Local Eml',
    applicationCategory: 'UtilitiesApplication',
    operatingSystem: 'Windows, macOS, Linux',
    description: t.desc,
    inLanguage: L.hreflang,
    url,
    downloadUrl: 'https://github.com/hwhang0917/local-eml/releases/latest',
    softwareHelp: SITE + L.docs,
    license: 'https://www.gnu.org/licenses/gpl-3.0.html',
    isAccessibleForFree: true,
    offers: { '@type': 'Offer', price: '0', priceCurrency: 'USD' },
    screenshot: `${SITE}img/${lang}/library.webp`,
    image,
    author: { '@type': 'Person', name: 'hwhang0917', url: 'https://github.com/hwhang0917' },
  }
  return [
    START,
    `  <title>${esc(t.title)}</title>`,
    `  <meta name="description" content="${esc(t.desc)}" />`,
    `  <link rel="canonical" href="${url}" />`,
    ...alts,
    `  <link rel="alternate" hreflang="x-default" href="${SITE}" />`,
    `  <meta property="og:type" content="website" />`,
    `  <meta property="og:site_name" content="Local Eml" />`,
    `  <meta property="og:url" content="${url}" />`,
    `  <meta property="og:title" content="${esc(t.ogTitle)}" />`,
    `  <meta property="og:description" content="${esc(t.desc)}" />`,
    `  <meta property="og:locale" content="${L.og}" />`,
    ...Object.entries(LOCALES)
      .filter(([k]) => k !== lang)
      .map(([, o]) => `  <meta property="og:locale:alternate" content="${o.og}" />`),
    `  <meta property="og:image" content="${image}" />`,
    `  <meta property="og:image:width" content="1200" />`,
    `  <meta property="og:image:height" content="630" />`,
    `  <meta property="og:image:alt" content="${esc(t.ogTitle)}" />`,
    `  <meta name="twitter:card" content="summary_large_image" />`,
    `  <meta name="twitter:title" content="${esc(t.ogTitle)}" />`,
    `  <meta name="twitter:description" content="${esc(t.desc)}" />`,
    `  <meta name="twitter:image" content="${image}" />`,
    `  <script type="application/ld+json">`,
    JSON.stringify(ld, null, 2).replace(/^/gm, '  '),
    `  </script>`,
    `  ${END}`,
  ].join('\n')
}

function setHead(html, block) {
  const a = html.indexOf(START)
  const b = html.indexOf(END)
  if (a < 0 || b < a) throw new Error('seo markers not found in index.html')
  return html.slice(0, a) + block.trimStart() + html.slice(b + END.length)
}

// Replace the inner HTML of every element carrying data-i18n="key". Finds
// the matching close tag by counting nested tags of the same name.
function fillI18n(html, t) {
  const open = /<([a-zA-Z][\w-]*)\b[^>]*\sdata-i18n="([^"]+)"[^>]*>/g
  let out = ''
  let last = 0
  let m
  while ((m = open.exec(html))) {
    const [tag, name, key] = m
    const start = m.index + tag.length
    const re = new RegExp(`<(/?)${name}\\b[^>]*>`, 'gi')
    re.lastIndex = start
    let depth = 1
    let end = -1
    let c
    while ((c = re.exec(html))) {
      depth += c[1] ? -1 : 1
      if (depth === 0) {
        end = c.index
        break
      }
    }
    if (end < 0) throw new Error(`no closing </${name}> for data-i18n="${key}"`)
    if (t[key] === undefined) continue
    out += html.slice(last, start) + t[key]
    last = end
    open.lastIndex = end
  }
  return out + html.slice(last)
}

// A language copy lives one folder down, so relative links and assets need
// "../" in front. Absolute URLs, root paths and #anchors stay as they are.
function relink(html) {
  return html.replace(/\b(href|src)="(?![a-z][a-z0-9+.-]*:|[#/?]|\.\.\/)([^"]*)"/gi, '$1="../$2"')
}

function langPage(root, lang, t) {
  let html = setHead(root, headBlock(lang, t))
  html = fillI18n(html, t)
  html = html.replace(/<html lang="en">/, `<html lang="${lang}" data-lang="${lang}" data-root="../">`)
  html = html.replace(new RegExp(`(<select id="lang-select"[\\s\\S]*?<option value="${lang}")`), '$1 selected')
  html = html.replace(/img\/en\//g, `img/${lang}/`)
  html = html.replace(/(id="nav-docs" href=")docs\//, `$1${LOCALES[lang].docs}`)
  const plain = (s) => s.replace(/<[^>]+>/g, '')
  html = html.replace(/(id="hero-img"[^>]*alt=")[^"]*"/, `$1${esc(plain(t['screens.cap.library']))}"`)
  return relink(html)
}

function sitemap(docsSitemap) {
  const links = Object.values(LOCALES)
    .map((o) => `<xhtml:link rel="alternate" hreflang="${o.hreflang}" href="${SITE}${o.dir}"/>`)
    .join('')
  const intro = Object.values(LOCALES).map(
    (o) => `<url><loc>${SITE}${o.dir}</loc>${links}<xhtml:link rel="alternate" hreflang="x-default" href="${SITE}"/></url>`,
  )
  let docs = []
  if (fs.existsSync(docsSitemap)) {
    docs = fs.readFileSync(docsSitemap, 'utf8').match(/<url>[\s\S]*?<\/url>/g) || []
  }
  if (docs.length === 0) throw new Error(`no pages in ${docsSitemap}`)
  return (
    '<?xml version="1.0" encoding="UTF-8"?>\n' +
    '<urlset xmlns="http://www.sitemaps.org/schemas/sitemap/0.9" xmlns:xhtml="http://www.w3.org/1999/xhtml">\n' +
    [...intro, ...docs].join('\n') +
    '\n</urlset>\n'
  )
}

const args = process.argv.slice(2)
if (args[0] === '--source') {
  const dir = args[1] || 'docs/intro'
  const I18N = loadI18N(path.join(dir, 'app.js'))
  const file = path.join(dir, 'index.html')
  fs.writeFileSync(file, setHead(fs.readFileSync(file, 'utf8'), headBlock('en', I18N.en)))
  console.log(`updated ${file}`)
} else {
  const out = args[0]
  if (!out) {
    console.error('usage: build-intro.mjs <site-dir> | --source <intro-dir>')
    process.exit(2)
  }
  const I18N = loadI18N(path.join(out, 'app.js'))
  for (const [lang, o] of Object.entries(LOCALES)) {
    for (const k of ['title', 'ogTitle', 'desc']) if (!I18N[lang]?.[k]) throw new Error(`I18N.${lang}.${k} missing`)
    if (!fs.existsSync(path.join(out, 'img/og', `${lang}.jpg`))) throw new Error(`img/og/${lang}.jpg missing`)
    if (!o.dir) continue
    const root = fs.readFileSync(path.join(out, 'index.html'), 'utf8')
    fs.mkdirSync(path.join(out, o.dir), { recursive: true })
    fs.writeFileSync(path.join(out, o.dir, 'index.html'), langPage(root, lang, I18N[lang]))
  }
  const root = path.join(out, 'index.html')
  fs.writeFileSync(root, setHead(fs.readFileSync(root, 'utf8'), headBlock('en', I18N.en)))
  const xml = sitemap(path.join(out, 'docs/sitemap.xml'))
  fs.writeFileSync(path.join(out, 'sitemap.xml'), xml)
  console.log(`wrote ${Object.keys(LOCALES).length - 1} language pages and sitemap.xml (${xml.match(/<url>/g).length} URLs)`)
}
