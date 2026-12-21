<script setup lang="ts">
// The viewer's signature line: which kind of signature a message carries
// and, for S/MIME, whether it checks out. The check runs on the server
// against the certificate inside the message and a built-in list of email
// certificate authorities, so it never goes online.
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { CircleHelp, ShieldAlert, ShieldCheck, ShieldQuestionMark, ShieldX } from '@lucide/vue'
import { api, type SignatureCheck, type SignatureKind } from '@/lib/api'
import { formatDateAbsolute } from '@/lib/format'

const props = defineProps<{ sha: string; kind: SignatureKind }>()
const { t } = useI18n()

const check = ref<SignatureCheck | null>(null)
const failed = ref(false)

watch(() => props.sha, async (sha) => {
  check.value = null
  failed.value = false
  try {
    const c = await api.getSignature(sha)
    if (sha === props.sha) check.value = c
  } catch {
    if (sha === props.sha) failed.value = true
  }
}, { immediate: true })

type Tone = 'good' | 'warn' | 'bad' | 'neutral'

const state = computed(() => {
  const c = check.value
  const kindLabel = t(`viewer.signature.kind_${props.kind.replace('-', '_')}`)
  if (!c || failed.value) {
    return { tone: 'neutral' as Tone, icon: ShieldQuestionMark, title: kindLabel }
  }
  switch (c.status) {
    case 'verified':
      return c.address_mismatch || c.weak_algorithm
        ? { tone: 'warn' as Tone, icon: ShieldAlert, title: t('viewer.signature.verified') }
        : { tone: 'good' as Tone, icon: ShieldCheck, title: t('viewer.signature.verified') }
    case 'untrusted':
      return { tone: 'warn' as Tone, icon: ShieldAlert, title: t('viewer.signature.untrusted') }
    case 'invalid':
      return {
        tone: 'bad' as Tone,
        icon: ShieldX,
        title: t(c.reason === 'changed' ? 'viewer.signature.changed' : 'viewer.signature.broken'),
      }
    case 'unreadable':
      return { tone: 'neutral' as Tone, icon: ShieldQuestionMark, title: t('viewer.signature.unreadable') }
    default:
      return {
        tone: 'neutral' as Tone,
        icon: ShieldQuestionMark,
        title: c.reason === 'old_algorithm' ? t('viewer.signature.old_algorithm') : t('viewer.signature.not_checked', { kind: kindLabel }),
      }
  }
})

// Who signed, who vouched for them and when, then why it didn't verify.
const details = computed(() => {
  const c = check.value
  if (!c) return []
  const out: string[] = []
  const s = c.signer
  if (s) {
    // Many certificates use the address as their name; don't say it twice.
    const emails = (s.emails ?? []).filter((e) => e !== s.name?.toLowerCase())
    const who = [s.name, emails.length ? `<${emails.join(', ')}>` : ''].filter(Boolean).join(' ')
    const parts = [who && t('viewer.signature.signed_by', { who })]
    if (s.issuer) parts.push(t('viewer.signature.issued_by', { issuer: s.issuer }))
    if (c.signed_at) parts.push(t('viewer.signature.signed_on', { date: formatDateAbsolute(c.signed_at) }))
    const line = parts.filter(Boolean).join(' · ')
    if (line) out.push(line)
  }
  if (c.status !== 'verified' && c.reason) out.push(t(`viewer.signature.reason.${c.reason}`))
  if (c.address_mismatch && s?.emails?.length) {
    out.push(t('viewer.signature.address_mismatch', { emails: s.emails.join(', ') }))
  }
  return out
})

const toneClass: Record<Tone, string> = {
  good: 'border-green-600/30 bg-green-500/5 text-green-800 dark:text-green-300',
  warn: 'border-amber-500/40 bg-amber-500/5 text-amber-900 dark:text-amber-200',
  bad: 'border-destructive/40 bg-destructive/10 text-destructive',
  neutral: 'border-border bg-muted/40 text-foreground',
}
</script>

<template>
  <div
    :class="['flex items-start gap-2 rounded-md border px-3 py-2 text-sm', toneClass[state.tone]]"
    :role="state.tone === 'bad' ? 'alert' : undefined"
    :title="t('viewer.signature.offline_note')"
    data-testid="viewer-signature"
    :data-status="check?.status ?? 'loading'"
  >
    <component :is="state.icon" class="mt-0.5 h-4 w-4 shrink-0" aria-hidden="true" />
    <div class="min-w-0">
      <p class="font-medium">{{ state.title }}</p>
      <p v-for="(d, i) in details" :key="i" class="break-words text-xs opacity-90">{{ d }}</p>
      <p v-if="check?.weak_algorithm" class="break-words text-xs opacity-90" data-testid="signature-weak">
        {{ t('viewer.signature.weak_note') }}
        <!-- Focusable so keyboard users can reach the explanation too. -->
        <span
          role="img"
          tabindex="0"
          :title="t('viewer.signature.weak_help')"
          :aria-label="t('viewer.signature.weak_help')"
          class="ml-0.5 inline-flex cursor-help align-middle"
        >
          <CircleHelp class="h-3.5 w-3.5" aria-hidden="true" />
        </span>
      </p>
    </div>
  </div>
</template>
