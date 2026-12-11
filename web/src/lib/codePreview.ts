// Source code and Markdown attachments, previewed as text. Mailers usually
// send these as application/octet-stream, so the extension (or a well-known
// file name like Makefile) decides, with the content type as a fallback.
// The highlighter and Markdown renderer are lazily imported chunks: nothing
// here costs anything until someone opens a preview.

export type CodePreviewKind = 'code' | 'markdown'

export interface CodePreview {
  kind: CodePreviewKind
  /** highlight.js language name; 'plaintext' shows line numbers only. */
  language: string
}

// Bigger files are a download. Highlighting stops earlier (see
// HIGHLIGHT_MAX_BYTES): the file still shows, as plain text with line numbers.
export const CODE_PREVIEW_MAX_BYTES = 1024 * 1024
export const HIGHLIGHT_MAX_BYTES = 256 * 1024

const MARKDOWN_EXT = new Set(['md', 'markdown', 'mdown', 'mkd', 'mkdn'])

const BY_EXT: Record<string, string> = {
  js: 'javascript', mjs: 'javascript', cjs: 'javascript', jsx: 'javascript',
  ts: 'typescript', tsx: 'typescript', mts: 'typescript', cts: 'typescript',
  json: 'json', jsonc: 'json', json5: 'json', geojson: 'json', ipynb: 'json',
  html: 'xml', htm: 'xml', xhtml: 'xml', vue: 'xml', svelte: 'xml', xml: 'xml',
  xsd: 'xml', xsl: 'xml', xslt: 'xml', svg: 'xml', plist: 'xml', csproj: 'xml', pom: 'xml',
  css: 'css', scss: 'scss', less: 'less',
  yaml: 'yaml', yml: 'yaml',
  toml: 'ini', ini: 'ini', cfg: 'ini', conf: 'ini', properties: 'properties', env: 'ini',
  py: 'python', pyw: 'python', pyi: 'python',
  rb: 'ruby', go: 'go', rs: 'rust', java: 'java', kt: 'kotlin', kts: 'kotlin',
  swift: 'swift', scala: 'scala', dart: 'dart',
  c: 'c', h: 'c', cpp: 'cpp', cc: 'cpp', cxx: 'cpp', hpp: 'cpp', hh: 'cpp', hxx: 'cpp',
  cs: 'csharp', vb: 'vbnet', m: 'objectivec', mm: 'objectivec',
  php: 'php', pl: 'perl', pm: 'perl', lua: 'lua', r: 'r',
  sql: 'sql', graphql: 'graphql', gql: 'graphql',
  sh: 'bash', bash: 'bash', zsh: 'bash', ksh: 'bash',
  ps1: 'powershell', psm1: 'powershell', psd1: 'powershell',
  bat: 'dos', cmd: 'dos',
  diff: 'diff', patch: 'diff',
  dockerfile: 'dockerfile', mk: 'makefile', mak: 'makefile',
  log: 'plaintext', csv: 'plaintext', tsv: 'plaintext',
}

// Files known by their whole name rather than an extension.
const BY_NAME: Record<string, string> = {
  makefile: 'makefile', gnumakefile: 'makefile', dockerfile: 'dockerfile',
  containerfile: 'dockerfile', '.gitignore': 'plaintext', '.gitattributes': 'plaintext',
  '.editorconfig': 'ini', '.env': 'ini', '.bashrc': 'bash', '.zshrc': 'bash', '.profile': 'bash',
}

const BY_TYPE: Record<string, string> = {
  'application/json': 'json',
  'application/javascript': 'javascript',
  'application/x-javascript': 'javascript',
  'text/javascript': 'javascript',
  'application/typescript': 'typescript',
  'text/css': 'css',
  'text/html': 'xml',
  'application/xhtml+xml': 'xml',
  'text/xml': 'xml',
  'application/xml': 'xml',
  'application/yaml': 'yaml',
  'application/x-yaml': 'yaml',
  'text/yaml': 'yaml',
  'text/x-python': 'python',
  'text/x-python-script': 'python',
  'application/x-python-code': 'python',
  'text/x-c': 'c',
  'text/x-csrc': 'c',
  'text/x-chdr': 'c',
  'text/x-c++src': 'cpp',
  'text/x-java-source': 'java',
  'text/x-java': 'java',
  'text/x-go': 'go',
  'text/x-rust': 'rust',
  'text/x-ruby': 'ruby',
  'text/x-php': 'php',
  'application/x-httpd-php': 'php',
  'text/x-sh': 'bash',
  'application/x-sh': 'bash',
  'text/x-shellscript': 'bash',
  'application/sql': 'sql',
  'text/x-sql': 'sql',
  'text/x-diff': 'diff',
  'text/x-patch': 'diff',
  'text/csv': 'plaintext',
  'text/tab-separated-values': 'plaintext',
}

const MARKDOWN_TYPES = new Set(['text/markdown', 'text/x-markdown'])

export function codePreview(filename: string | undefined, contentType: string | undefined, size: number): CodePreview | null {
  if (size > CODE_PREVIEW_MAX_BYTES) return null
  const ct = (contentType ?? '').toLowerCase().split(';')[0].trim()
  const name = (filename ?? '').toLowerCase().split(/[\\/]/).pop() ?? ''
  const ext = name.lastIndexOf('.') > 0 ? name.slice(name.lastIndexOf('.') + 1) : ''
  if (MARKDOWN_EXT.has(ext) || MARKDOWN_TYPES.has(ct)) return { kind: 'markdown', language: 'markdown' }
  const language = BY_NAME[name] ?? BY_EXT[ext] ?? BY_TYPE[ct]
  return language ? { kind: 'code', language } : null
}

/**
 * Decodes attachment bytes as UTF-8, falling back to the legacy encodings
 * Korean, Japanese and Chinese mail still carries. Returns null for binary content:
 * a NUL byte early on means the extension lied.
 */
export function decodeText(bytes: Uint8Array, locale = 'en'): string | null {
  if (bytes.subarray(0, 8192).includes(0)) return null
  // EUC-KR (CP949) accepts nearly any byte pair, so Shift_JIS only gets a
  // chance first when the reader uses the app in Japanese. GB18030 (GBK)
  // is just as accepting, so it is only tried for readers in Chinese.
  const legacy = locale.startsWith('ja')
    ? ['shift_jis', 'euc-kr']
    : locale.startsWith('zh')
      ? ['gb18030', 'euc-kr', 'shift_jis']
      : ['euc-kr', 'shift_jis']
  for (const label of ['utf-8', ...legacy]) {
    try {
      return new TextDecoder(label, { fatal: true }).decode(bytes)
    } catch {
      // try the next encoding
    }
  }
  return new TextDecoder('utf-8').decode(bytes)
}

/**
 * Splits highlight.js output into one HTML string per source line. A token
 * can span lines (block comments, template strings), so the spans open at a
 * line break are closed at its end and reopened on the next line.
 */
export function splitHighlightedLines(html: string): string[] {
  const lines: string[] = []
  const open: string[] = []
  let cur = ''
  const re = /(<span[^>]*>)|(<\/span>)|(\n)|([^<\n]+)/g
  for (let m = re.exec(html); m; m = re.exec(html)) {
    if (m[1]) {
      open.push(m[1])
      cur += m[1]
    } else if (m[2]) {
      open.pop()
      cur += m[2]
    } else if (m[3]) {
      lines.push(cur + '</span>'.repeat(open.length))
      cur = open.join('')
    } else {
      cur += m[4]
    }
  }
  lines.push(cur)
  return lines
}
