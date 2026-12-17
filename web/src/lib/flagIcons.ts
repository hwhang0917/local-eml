import { Ban, ShieldAlert, ShieldCheck } from '@lucide/vue'
import type { Component } from 'vue'
import type { EmailFlag } from './api'

// Spam and phishing used to share one shield and differ only by amber vs red,
// which many colour-blind people can't tell apart. Each flag now has its own
// shape (the same ones the stats page uses), so the colour is a second cue.
export const FLAG_ICON: Record<Exclude<EmailFlag, ''>, Component> = {
  spam: Ban,
  phishing: ShieldAlert,
  safe: ShieldCheck,
}

export const flagIcon = (flag: EmailFlag): Component => (flag ? FLAG_ICON[flag] : ShieldAlert)
