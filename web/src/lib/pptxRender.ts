// PowerPoint (.pptx) to HTML for the attachment preview. Imported only when a
// preview opens (see DocumentPreview.vue), so the library costs nothing until
// then. @jvmr/pptx-to-html turns each slide into absolutely positioned HTML
// with pictures inlined as data: URLs; DOMPurify then strips anything active
// before it reaches the preview frame.
import { pptxToHtml } from '@jvmr/pptx-to-html'
import DOMPurify from 'dompurify'

export interface PptxSlide {
  html: string
  width: number
  height: number
}

export async function renderPptx(bytes: Uint8Array): Promise<PptxSlide[]> {
  const buffer = bytes.buffer.slice(bytes.byteOffset, bytes.byteOffset + bytes.byteLength) as ArrayBuffer
  // No width/height: each slide comes out at its own size, and the preview
  // scales it to fit the frame.
  const slides = await pptxToHtml(buffer)
  return slides.map((raw) => {
    const html = DOMPurify.sanitize(raw, {
      USE_PROFILES: { html: true, svg: true },
      FORBID_TAGS: ['style', 'form', 'input', 'button', 'textarea', 'select'],
    })
    // A <template> is inert, so reading the size doesn't decode any picture.
    const tmp = document.createElement('template')
    tmp.innerHTML = html
    const slide = tmp.content.querySelector<HTMLElement>('.slide')
    return {
      html,
      width: parseFloat(slide?.style.width ?? '') || 960,
      height: parseFloat(slide?.style.height ?? '') || 540,
    }
  })
}
