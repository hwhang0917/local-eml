// A small, fixed mailbox for the layout tests: English, Korean, Japanese and Chinese
// senders and subjects, with attachments of the kinds the UI labels
// differently (PDF, HWP, Office, image, text). Everything is generated here so
// CI needs no fixture files and every run sees the same data.

const people = [
  ['Jamie Park', 'jamie@example.com'],
  ['김민준', 'minjun.kim@example.co.kr'],
  ['이서연', 'seoyeon@example.co.kr'],
  ['田中 陽子', 'yoko.tanaka@example.jp'],
  ['佐藤 健', 'ken.sato@example.jp'],
  ['王伟', 'wang.wei@example.cn'],
  ['Alex Kim', 'alex@example.com'],
  ['Billing Team', 'billing@shop.example.com'],
] as const

const subjects = [
  'Quarterly report draft',
  '2026년 사업계획서 검토 요청드립니다',
  '견적서 송부의 건',
  '会議の議事録を共有します',
  'Re: Project files',
  '첨부파일 확인 부탁드립니다',
  'Your receipt from Example Shop',
  '来週の打ち合わせについて',
  'Fwd: 월간 보고서',
  'Weekly sync notes',
  '請求書の送付について',
  '회의록 정리',
  '关于下周项目评审会议的安排',
  '请查收本月的对账单和发票',
]

// 1x1 transparent PNG.
const png =
  'iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mNkYAAAAAYAAjCB0C8AAAAASUVORK5CYII='

const attachments: [string, string, string][] = [
  ['quarterly-report-final.pdf', 'application/pdf', Buffer.from('%PDF-1.4\n%%EOF\n').toString('base64')],
  ['2026년_사업계획서_최종.hwp', 'application/x-hwp', Buffer.from('hwp').toString('base64')],
  ['見積書_第3版.xlsx', 'application/vnd.openxmlformats-officedocument.spreadsheetml.sheet', Buffer.from('xlsx').toString('base64')],
  ['사진.png', 'image/png', png],
  ['notes.md', 'text/markdown', Buffer.from('# Notes\n\n- one\n- two\n').toString('base64')],
  ['회의록.docx', 'application/vnd.openxmlformats-officedocument.wordprocessingml.document', Buffer.from('docx').toString('base64')],
]

function b64h(s: string): string {
  return `=?UTF-8?B?${Buffer.from(s).toString('base64')}?=`
}

function addr([name, email]: readonly [string, string]): string {
  return `${b64h(name)} <${email}>`
}

export function seedEmails(count = 36): { name: string; body: string }[] {
  const out: { name: string; body: string }[] = []
  for (let i = 0; i < count; i++) {
    const from = people[i % people.length]
    const to = people[(i + 3) % people.length]
    const subject = subjects[i % subjects.length]
    const date = new Date(Date.UTC(2026, 10, 1 + (i % 28), 1 + (i % 20), i % 60))
    const text = `${subject}\n\n안녕하세요. 자료를 첨부합니다. 確認をお願いします. Thanks!\n`
    const headers = [
      `From: ${addr(from)}`,
      `To: ${addr(to)}`,
      `Subject: ${b64h(subject)}`,
      `Date: ${date.toUTCString().replace('GMT', '+0000')}`,
      `Message-ID: <seed-${i}@example.com>`,
      'MIME-Version: 1.0',
    ]
    const att = i % 3 === 0 ? [] : [attachments[i % attachments.length]]
    let body: string
    if (att.length === 0) {
      headers.push('Content-Type: text/plain; charset=utf-8', 'Content-Transfer-Encoding: base64')
      body = Buffer.from(text).toString('base64')
    } else {
      const b = `b${i}`
      headers.push(`Content-Type: multipart/mixed; boundary="${b}"`)
      body = [
        `--${b}`,
        'Content-Type: text/plain; charset=utf-8',
        'Content-Transfer-Encoding: base64',
        '',
        Buffer.from(text).toString('base64'),
        ...att.flatMap(([name, type, data]) => [
          `--${b}`,
          `Content-Type: ${type}; name="${b64h(name)}"`,
          `Content-Disposition: attachment; filename*=UTF-8''${encodeURIComponent(name)}`,
          'Content-Transfer-Encoding: base64',
          '',
          data,
        ]),
        `--${b}--`,
        '',
      ].join('\r\n')
    }
    out.push({ name: `seed-${i}.eml`, body: headers.join('\r\n') + '\r\n\r\n' + body })
  }
  return out
}
