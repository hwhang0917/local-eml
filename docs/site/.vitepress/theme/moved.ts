// Sections that moved to another page when the guide was regrouped
// (December 2026). Old links, from the app, the README or bookmarks, land on
// the new place. Keys and values are paths under /docs/ without the
// extension, plus the #hash. Pages that no longer exist at all (faq,
// settings-cli) are redirected by small HTML files in public/ instead,
// because GitHub Pages answers those with its own 404.
const sections: Record<string, Record<string, string>> = {
  search: {
    'exporting-search-results': 'backup',
    '검색-결과-내보내기': 'backup#exporting-search-results',
    'selecting-several-messages': 'library',
    '여러-메일-한꺼번에-선택하기': 'library',
    '複数のメールを選択する': 'library',
    'undo-and-redo': 'library',
    '실행-취소와-다시-실행': 'library',
    '元に戻す・やり直す': 'library',
    'reading-a-message': 'library',
    '메일-읽기': 'library',
    'メールを読む': 'library',
    'folder-view': 'library',
  },
  import: {
    exporting: 'backup',
    'automatic-backup': 'backup',
    'encrypted-backups': 'backup',
  },
  install: {
    'use-it-in-a-browser-without-installing': 'web-version',
    '설치-없이-브라우저에서-쓰기': 'web-version',
    'インストールせずにブラウザで使う': 'web-version',
  },
}

/** Where an old /docs/ path and hash now live, or null if it didn't move. */
export function movedTo(path: string, hash: string): string | null {
  const m = path.match(/^(ko\/|ja\/)?([a-z-]+)$/)
  if (!m || !hash) return null
  const [, locale = '', page] = m
  const id = decodeURIComponent(hash.replace(/^#/, '')).normalize('NFC')
  const to = sections[page]?.[id]
  if (!to) return null
  // A target without its own hash keeps the old one: the heading moved with
  // its id. web-version is a whole page, so it takes none.
  const target = to.includes('#') || to === 'web-version' ? to : `${to}#${id}`
  return locale + target
}
