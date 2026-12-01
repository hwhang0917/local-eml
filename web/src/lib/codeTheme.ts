// Token colors for highlighted code, light and dark (GitHub's palette). One
// stylesheet serves both the in-app code view and the Markdown frame, which
// can't see the app's CSS.
export const TOKEN_CSS = `
.hljs-comment,.hljs-quote,.hljs-meta{color:#6e7781}
.hljs-keyword,.hljs-selector-tag,.hljs-meta .hljs-keyword,.hljs-doctag,.hljs-template-tag{color:#cf222e}
.hljs-string,.hljs-regexp,.hljs-meta .hljs-string{color:#0a3069}
.hljs-number,.hljs-literal,.hljs-attr,.hljs-attribute,.hljs-symbol,.hljs-variable.constant_,.hljs-selector-attr,.hljs-selector-class,.hljs-selector-id,.hljs-operator{color:#0550ae}
.hljs-title,.hljs-title.function_,.hljs-title.class_{color:#8250df}
.hljs-type,.hljs-built_in,.hljs-variable,.hljs-params,.hljs-template-variable,.hljs-property{color:#953800}
.hljs-name,.hljs-tag,.hljs-selector-pseudo,.hljs-bullet{color:#116329}
.hljs-section{color:#0550ae;font-weight:600}
.hljs-emphasis{font-style:italic}
.hljs-strong{font-weight:600}
.hljs-addition{color:#116329;background:#dafbe1}
.hljs-deletion{color:#82071e;background:#ffebe9}
.dark .hljs-comment,.dark .hljs-quote,.dark .hljs-meta{color:#8b949e}
.dark .hljs-keyword,.dark .hljs-selector-tag,.dark .hljs-meta .hljs-keyword,.dark .hljs-doctag,.dark .hljs-template-tag{color:#ff7b72}
.dark .hljs-string,.dark .hljs-regexp,.dark .hljs-meta .hljs-string{color:#a5d6ff}
.dark .hljs-number,.dark .hljs-literal,.dark .hljs-attr,.dark .hljs-attribute,.dark .hljs-symbol,.dark .hljs-variable.constant_,.dark .hljs-selector-attr,.dark .hljs-selector-class,.dark .hljs-selector-id,.dark .hljs-operator{color:#79c0ff}
.dark .hljs-title,.dark .hljs-title.function_,.dark .hljs-title.class_{color:#d2a8ff}
.dark .hljs-type,.dark .hljs-built_in,.dark .hljs-variable,.dark .hljs-params,.dark .hljs-template-variable,.dark .hljs-property{color:#ffa657}
.dark .hljs-name,.dark .hljs-tag,.dark .hljs-selector-pseudo,.dark .hljs-bullet{color:#7ee787}
.dark .hljs-section{color:#79c0ff}
.dark .hljs-addition{color:#aff5b4;background:#033a16}
.dark .hljs-deletion{color:#ffdcd7;background:#67060c}
`

/** Adds the token colors to the app's document once. */
export function ensureTokenStyles() {
  if (document.getElementById('code-token-styles')) return
  const style = document.createElement('style')
  style.id = 'code-token-styles'
  style.textContent = TOKEN_CSS
  document.head.append(style)
}
