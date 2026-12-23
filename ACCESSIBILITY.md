# Accessibility

Local Eml is for anyone who keeps old email: someone moving off Outlook, a family archiving a parent's mailbox, an office keeping records. That includes people who use a keyboard instead of a mouse, a screen reader, large text or zoom, high contrast, or who find motion or tightly packed text hard. We want all of them to be able to search and read their mail, and to contribute to the project.

This page says what we aim for, what we've checked, what is still missing, and how to tell us about a barrier.

## What we aim for

- **Target:** we work toward [WCAG 2.2 Level AA](https://www.w3.org/TR/WCAG22/). This is a goal that guides our work, not a claim that the app has been verified to meet it.
- **Keyboard:** everything works without a mouse, with a visible focus ring and a sensible Tab order. The Library has its own keys (`j`/`k` to move, `Enter` to open, `?` for the full list), and a "Skip to main content" link is the first Tab stop on every page. Shortcuts that are a single letter, number or symbol can be turned off under **Settings → Accessibility**, so voice control or an accidental key press doesn't trigger them.
- **Screen readers:** pages have one main heading and named landmarks, icon buttons have names, toggles announce whether they're on, and moving to another page puts focus on its heading.
- **Seeing the screen:** text and buttons meet contrast in both light and dark themes, colour is never the only cue, and the app reflows at 200% and 400% zoom without sideways scrolling.
- **Reading aids**, under **Settings → Accessibility**:
  - **Text size** XS to XL, applied to HTML emails too.
  - **Colour vision** for red–green or blue–yellow colour blindness.
  - **Font** Atkinson Hyperlegible or OpenDyslexic, which some people with dyslexia or low vision find easier to read.
  - **Spacing: Wide** for more room between letters, words and lines.
- **Theme:** System, Light or Dark, under **Settings → General**.
- **Your system settings:** "reduce motion" turns animations off, and Windows High Contrast keeps selected rows and active buttons visible.
- **Languages:** the app is in English, Korean, Japanese and Simplified Chinese, and tells assistive technology which language each page is in so it is read with the right voice.

## What we've checked

As of December 2026 (v0.21), using:

- **axe-core** (WCAG 2.2 AA rules plus best practices), run in Chromium through Playwright on the main pages, in light and dark: Library (classic and folder view), the email viewer, Attachments, Contacts, Import, Export, Stats, Settings, the sign-in page and the website's landing page.
- **Keyboard-only passes** through the same pages.
- **Zoom and reflow** at 200% and 400%, forced colours (High Contrast) and reduced motion, emulated in Chromium.
- Automated **line-break and overflow tests** (`web/e2e`) in all four languages, at every text size, from 360px to 1280px wide. These run in CI.

## Known limitations

- **Not yet tested with a real screen reader by ear.** The structure is checked by tools, but nobody has yet worked through the app with NVDA, JAWS, VoiceOver or Orca. Reports from people who use them are especially welcome.
- **HTML emails are as accessible as their senders made them.** Local Eml shows each email as it was sent: images without alt text, tiny grey text or layout tables come from the sender. Text size, font and spacing settings do reach HTML emails, and the **Plain text** tab often reads better with a screen reader.
- **Attachment previews** (PDF, Word, PowerPoint, Excel, HWP) are drawn by third-party viewers and may be hard to use with assistive technology. **Read as text**, above the preview, shows the words instead, with a heading for each page, slide or sheet. It can't read scanned pages, text inside pictures, or the older DOC, XLS and PPT formats. Downloading the file and opening it in your usual app always works.
- **The documentation site** (`/docs/`) uses VitePress's default theme and hasn't had its own audit.
- **Phones** are blocked on purpose. Local Eml is a desktop app, and a narrow desktop window is supported.

## Reporting a barrier

If something gets in your way, please [open an accessibility issue](https://github.com/hwhang0917/local-eml/issues/new?template=accessibility.yml). Reports like this help the project, and we're glad to get them.

It helps to include:

- What you were trying to do, and what happened instead.
- Where in the app it happened (for example Library, the email viewer, or Settings → Backup).
- Steps to reproduce, if you can.
- Your operating system, browser or app window, and any assistive technology or settings you use.
- A screenshot or recording, only if you're comfortable sharing one. **Remove private mail content first.**

You never need to tell us about a diagnosis or anything personal. Just tell us what got in the way.

### How much it gets in your way

The issue form asks for a best guess. We may adjust it when we look at the issue.

- **Critical:** you can't do a core task at all, such as reading, searching or importing mail.
- **Serious:** you can do it, but only with a lot of effort or a workaround.
- **Moderate:** annoying or inconsistent.
- **Minor:** a small issue with little effect.

### What happens next

Local Eml is maintained by one person, so these are honest goals, not service-level promises:

- We reply to each report, usually within a few days, and say what we'll do.
- Critical and serious barriers are worked on before new features, aiming for the next release. If a fix will take longer, we'll say why and share a workaround if there is one.
- We may ask you to try a fix before closing the issue.

## For contributors

If your change touches the interface:

- **Keyboard:** go through your change with the keyboard only. Start shortcut handlers with `ignoreShortcut` from `web/src/lib/keys.ts`, so the single-key switch covers them. Tab order should make sense, focus should always be visible, nothing should trap focus, and dialogs and menus should close with `Esc` and return focus.
- **Names and roles:** icon-only buttons need an `aria-label`, toggles need `aria-pressed` or `aria-expanded`, and status that changes on its own (progress, results) needs a live region.
- **Colour:** don't use colour as the only cue. Check text contrast (4.5:1, or 3:1 for large text) in both light and dark.
- **Text:** keep sizes in `rem` so the Text size setting reaches them. Add new strings to all four locale files.
- **Motion:** new animations should be skipped when reduce motion is on. The global rule in `web/src/style.css` already covers CSS animations and transitions.
- **Check it:** run axe ([axe DevTools](https://www.deque.com/axe/devtools/) in your browser is enough) on the pages you changed, and run `make layout-test` for line breaks. Mention what you checked in the pull request.

## Feedback

Accessibility is ongoing work. If you have ideas for this page or for how the project handles accessibility, please open an issue or a pull request.

Maintainer: [@hwhang0917](https://github.com/hwhang0917).
