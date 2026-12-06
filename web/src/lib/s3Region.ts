// AWS regions as the SDK bundled with this build lists them. The form uses
// the list for suggestions and typo hints only: a well-formed name that is
// missing here still goes through, so regions AWS opens later keep working.
export const awsRegions: { code: string; name: string }[] = [
  { code: 'us-east-1', name: 'US East (N. Virginia)' },
  { code: 'us-east-2', name: 'US East (Ohio)' },
  { code: 'us-west-1', name: 'US West (N. California)' },
  { code: 'us-west-2', name: 'US West (Oregon)' },
  { code: 'ca-central-1', name: 'Canada (Central)' },
  { code: 'ca-west-1', name: 'Canada West (Calgary)' },
  { code: 'mx-central-1', name: 'Mexico (Central)' },
  { code: 'sa-east-1', name: 'South America (São Paulo)' },
  { code: 'eu-west-1', name: 'Europe (Ireland)' },
  { code: 'eu-west-2', name: 'Europe (London)' },
  { code: 'eu-west-3', name: 'Europe (Paris)' },
  { code: 'eu-central-1', name: 'Europe (Frankfurt)' },
  { code: 'eu-central-2', name: 'Europe (Zurich)' },
  { code: 'eu-north-1', name: 'Europe (Stockholm)' },
  { code: 'eu-south-1', name: 'Europe (Milan)' },
  { code: 'eu-south-2', name: 'Europe (Spain)' },
  { code: 'ap-northeast-1', name: 'Asia Pacific (Tokyo)' },
  { code: 'ap-northeast-2', name: 'Asia Pacific (Seoul)' },
  { code: 'ap-northeast-3', name: 'Asia Pacific (Osaka)' },
  { code: 'ap-east-1', name: 'Asia Pacific (Hong Kong)' },
  { code: 'ap-east-2', name: 'Asia Pacific (Taipei)' },
  { code: 'ap-southeast-1', name: 'Asia Pacific (Singapore)' },
  { code: 'ap-southeast-2', name: 'Asia Pacific (Sydney)' },
  { code: 'ap-southeast-3', name: 'Asia Pacific (Jakarta)' },
  { code: 'ap-southeast-4', name: 'Asia Pacific (Melbourne)' },
  { code: 'ap-southeast-5', name: 'Asia Pacific (Malaysia)' },
  { code: 'ap-southeast-6', name: 'Asia Pacific (New Zealand)' },
  { code: 'ap-southeast-7', name: 'Asia Pacific (Thailand)' },
  { code: 'ap-south-1', name: 'Asia Pacific (Mumbai)' },
  { code: 'ap-south-2', name: 'Asia Pacific (Hyderabad)' },
  { code: 'me-south-1', name: 'Middle East (Bahrain)' },
  { code: 'me-central-1', name: 'Middle East (UAE)' },
  { code: 'il-central-1', name: 'Israel (Tel Aviv)' },
  { code: 'af-south-1', name: 'Africa (Cape Town)' },
  { code: 'cn-north-1', name: 'China (Beijing)' },
  { code: 'cn-northwest-1', name: 'China (Ningxia)' },
  { code: 'us-gov-east-1', name: 'AWS GovCloud (US-East)' },
  { code: 'us-gov-west-1', name: 'AWS GovCloud (US-West)' },
]

const known = new Set(awsRegions.map((r) => r.code))

// Same rule as importer.CheckRegion on the server: every AWS partition's
// naming, with no leading zero in the number.
const shape = /^(?:[a-z]{2}(?:-(?:gov|iso[a-z]?))?|eusc-[a-z]{2})-[a-z]+-[1-9][0-9]*$/

export interface RegionCheck {
  /**
   * invalid: can't be an AWS region, and the server refuses it too.
   * unknown: well formed but not in this build's list, so new or a typo.
   */
  status: 'ok' | 'invalid' | 'unknown'
  suggestion?: string
}

function distance(a: string, b: string): number {
  const prev = Array.from({ length: b.length + 1 }, (_, i) => i)
  for (let i = 1; i <= a.length; i++) {
    let diag = prev[0]
    prev[0] = i
    for (let j = 1; j <= b.length; j++) {
      const up = prev[j]
      prev[j] = Math.min(prev[j] + 1, prev[j - 1] + 1, diag + (a[i - 1] === b[j - 1] ? 0 : 1))
      diag = up
    }
  }
  return prev[b.length]
}

function nearest(region: string, maxDistance: number): string | undefined {
  let best: string | undefined
  let bestD = maxDistance + 1
  for (const code of known) {
    const d = distance(region, code)
    if (d < bestD) {
      best = code
      bestD = d
    }
  }
  return best
}

/**
 * Checks a region typed for AWS. With a custom endpoint anything goes, since
 * S3-compatible services name regions freely; an empty region is left to the
 * SDK's default chain.
 */
export function checkAwsRegion(raw: string | undefined, endpoint: string | undefined): RegionCheck {
  const region = raw?.trim() ?? ''
  if (!region || endpoint?.trim()) return { status: 'ok' }
  if (known.has(region)) return { status: 'ok' }

  const cleaned = region
    .toLowerCase()
    .split(/[\s_-]+/)
    .filter(Boolean)
    .join('-')
    .replace(/-0+(\d)/g, '-$1')

  if (!shape.test(region)) {
    // A city typed in place of the code ("seoul", "Tokyo") names its region.
    const byCity = region.length >= 3
      ? awsRegions.find((r) => r.name.toLowerCase().includes(`(${region.toLowerCase()})`))?.code
      : undefined
    const suggestion = byCity ?? (shape.test(cleaned) ? cleaned : nearest(cleaned, 3))
    return { status: 'invalid', suggestion }
  }
  return { status: 'unknown', suggestion: nearest(region, 2) }
}
