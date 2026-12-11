// Phones and tablets get a notice in place of the app. Local Eml is a desktop
// mail viewer: its server only listens on the computer it runs on, so a
// phone only ever reaches the browser builds (/demo and /app), and those
// stop before they download anything (demo/unkernel/site/*/boot.js, same
// rule). The check goes by device, not window width, so a desktop window
// of any size keeps working.
export function isMobileDevice(nav: Navigator = navigator): boolean {
  const n = nav as Navigator & { userAgentData?: { mobile?: boolean } }
  if (n.userAgentData?.mobile === true) return true
  const ua = n.userAgent || ''
  if (/Android|iPhone|iPad|iPod|Mobile|Silk|Kindle/i.test(ua)) return true
  // iPadOS Safari says "Macintosh", but no Mac has a touch screen.
  return /Macintosh/.test(ua) && (n.maxTouchPoints ?? 0) > 1
}
