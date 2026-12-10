// Runs in every page the app's own window shows (see window_wails.go), so
// the window behaves the same whatever version of the server drew the page:
// new-tab links become app windows, the title bar follows the page title,
// and the app can ask a yes/no question in the page.
(function () {
  if (window.top !== window || window.__localEmlHost) return
  var post = function (msg) {
    try {
      if (window.chrome && window.chrome.webview && window.chrome.webview.postMessage) {
        window.chrome.webview.postMessage(msg)
        return true
      }
      var wk = window.webkit && window.webkit.messageHandlers && window.webkit.messageHandlers.external
      if (wk && wk.postMessage) {
        wk.postMessage(msg)
        return true
      }
    } catch (e) {}
    return false
  }
  // The app only runs script in a window whose page has announced itself.
  if (!post('wails:runtime:ready')) return
  window.__localEmlHost = true

  function openInApp(url) {
    var abs
    try {
      abs = new URL(url, window.location.href)
    } catch (e) {
      return false
    }
    if (abs.protocol !== 'http:' && abs.protocol !== 'https:') return false
    return post('local-eml:open ' + abs.href)
  }
  function onLinkClick(e) {
    if (e.defaultPrevented || (e.button !== 0 && e.button !== 1)) return
    var a = e.target && e.target.closest && e.target.closest('a[href]')
    if (!a || a.hasAttribute('download')) return
    if (!(a.target === '_blank' || e.button === 1 || e.ctrlKey || e.metaKey || e.shiftKey)) return
    if (openInApp(a.href)) e.preventDefault()
  }
  // Bubble phase, so a page handler that deals with the click itself wins.
  window.addEventListener('click', onLinkClick)
  window.addEventListener('auxclick', onLinkClick)
  var browserOpen = window.open.bind(window)
  window.open = function (url, target, features) {
    if (url && openInApp(String(url))) return null
    return browserOpen(url, target, features)
  }

  var lastTitle = null
  setInterval(function () {
    if (document.title && document.title !== lastTitle) {
      lastTitle = document.title
      post('local-eml:title ' + lastTitle)
    }
  }, 400)

  // The close question, for a page that has no dialog of its own for it.
  window.__localEmlAsk = function (q) {
    if (!document.body) return
    var old = document.getElementById('local-eml-ask')
    if (old) old.remove()
    var dark = document.documentElement.classList.contains('dark')
    var wrap = document.createElement('div')
    wrap.id = 'local-eml-ask'
    wrap.style.cssText =
      'position:fixed;inset:0;z-index:2147483647;display:flex;align-items:center;justify-content:center;' +
      'background:rgba(0,0,0,.4);backdrop-filter:blur(4px);font:15px/1.5 system-ui,sans-serif'
    var card = document.createElement('div')
    card.setAttribute('role', 'alertdialog')
    card.style.cssText =
      'max-width:440px;margin:16px;padding:24px;border-radius:14px;box-shadow:0 10px 40px rgba(0,0,0,.3);' +
      (dark ? 'background:#1c1c1e;color:#f2f2f2' : 'background:#fff;color:#111')
    var h = document.createElement('div')
    h.textContent = q.title
    h.style.cssText = 'font-size:18px;font-weight:600;margin-bottom:8px'
    var p = document.createElement('div')
    p.textContent = q.body
    p.style.cssText = 'opacity:.7;margin-bottom:20px'
    var row = document.createElement('div')
    row.style.cssText = 'display:flex;justify-content:flex-end;gap:8px'
    var btn = 'padding:7px 16px;border-radius:999px;font:inherit;cursor:pointer;'
    var no = document.createElement('button')
    no.textContent = q.no
    no.style.cssText = btn + 'background:transparent;color:inherit;border:1px solid ' + (dark ? '#555' : '#ccc')
    var yes = document.createElement('button')
    yes.textContent = q.yes
    yes.style.cssText = btn + 'border:0;color:#fff;background:' + (q.danger ? '#e5362b' : '#0a66d0')
    var close = function () {
      wrap.remove()
      window.removeEventListener('keydown', onKey, true)
    }
    var onKey = function (e) {
      if (e.key === 'Escape') close()
    }
    no.onclick = close
    yes.onclick = function () {
      close()
      post('local-eml:close-confirmed')
    }
    wrap.onclick = function (e) {
      if (e.target === wrap) close()
    }
    window.addEventListener('keydown', onKey, true)
    row.appendChild(no)
    row.appendChild(yes)
    card.appendChild(h)
    card.appendChild(p)
    card.appendChild(row)
    wrap.appendChild(card)
    document.body.appendChild(wrap)
    no.focus()
    post('local-eml:ack')
  }
})()
