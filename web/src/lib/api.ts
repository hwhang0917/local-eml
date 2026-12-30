import { API_ROOT } from '@/lib/base'
import { locked } from '@/lib/auth'
export type EmailFlag = '' | 'spam' | 'phishing' | 'safe'
// Spam and phishing hide the message and strip it to text; safe only mutes
// the phishing heuristic.
export const quarantined = (flag: EmailFlag) => flag === 'spam' || flag === 'phishing'

export interface RiskReason {
  code: string
  detail?: string
}

export type SignatureKind = 'pgp' | 'pgp-inline' | 'smime'

/**
 * The viewer's signature check. S/MIME is verified offline against the
 * certificate inside the mail; PGP is only reported (status not_checked).
 */
export interface SignatureCheck {
  /** '' when the message isn't signed. */
  kind: SignatureKind | ''
  status?: 'verified' | 'untrusted' | 'invalid' | 'unreadable' | 'not_checked'
  /** Why it didn't verify: changed, bad_signature, unknown_issuer, self_signed, expired,
   *  wrong_usage, no_certificate, malformed, old_algorithm, pgp. */
  reason?: string
  signer?: {
    name?: string
    emails?: string[]
    org?: string
    issuer?: string
    not_before: string
    not_after: string
  }
  signed_at?: string
  /** The certificate names addresses and From isn't one of them. */
  address_mismatch?: boolean
  /** Verified, but signed with SHA-1, which can be forged today. */
  weak_algorithm?: boolean
}

export interface Email {
  id: number
  sha256: string
  filename: string
  subject: string
  from: string
  to: string[]
  cc: string[]
  message_id: string
  /** Conversation key; absent when the message has no Message-ID at all. */
  thread_id?: string
  /** Only in grouped listings: number of messages in this row's conversation. */
  thread_count?: number
  sent_at: string
  received_at: string
  size_bytes: number
  has_attachments: boolean
  attachment_count: number
  imported_at: string
  starred: boolean
  /** Meaningful only while read tracking is on; new messages start unread. */
  read: boolean
  /** '' or 'spam' | 'phishing'. Flagged mail is hidden and plain-text only. */
  flag: EmailFlag
  /** Phishing heuristics' findings; empty when clean, null when not yet assessed. */
  risk: RiskReason[] | null
  /** Set when the message carries a PGP or S/MIME signature. */
  signature?: SignatureKind
  /** Row exists but its .eml is gone from disk. */
  blob_missing?: boolean
  /** .eml is on disk but no row exists; metadata was parsed from the file. */
  not_indexed?: boolean
  /** Absent when uncategorized. Resolve against the cached category list. */
  category_id?: number
}

/** Where a message is filed in the folder view: a folder of one account or imported file. */
export interface EmailFolder {
  folder_id: number
  source_id: number
  source_kind: MailSourceKind
  source_name: string
  /** "" is the account or file itself. */
  path: string
}

/** Another stored copy of the same email (same Message-ID and date, different bytes). */
export interface EmailCopy {
  sha256: string
  folders: EmailFolder[] | null
}

/** What GET /api/emails/:sha adds to an Email. */
/** The per-message state a person can change: star, read, flag, category. */
export type EmailState = Pick<Email, 'sha256' | 'starred' | 'read' | 'flag' | 'category_id'>

export interface EmailDetailInfo extends Email {
  /** Empty or null: Unsorted. */
  folders?: EmailFolder[] | null
  copies?: EmailCopy[] | null
}

export type MailSourceKind = 'imap' | 's3' | 'pst' | 'mbox' | 'zip' | 'folder' | 'upload'

export interface FolderCount {
  id: number
  /** "/"-separated; "" is the source itself. */
  path: string
  role?: 'inbox' | 'sent'
  /** The name given in the folder view; replaces the last part of path. */
  label?: string
  /** Messages filed directly here, not in subfolders. */
  total: number
  unread: number
}

export interface MailSource {
  id: number
  kind: MailSourceKind
  name: string
  /** The name given in the folder view; shown instead of name. */
  label?: string
  folders: FolderCount[]
}

export interface FolderTree {
  sources: MailSource[]
  unsorted: number
  unsorted_unread: number
}

export type BackupEvery = 'off' | 'daily' | 'weekly'

export type BackupFolderKind = 'encrypted' | 'plain' | 'none' | 'missing'

export interface BackupState {
  dir: string
  every: BackupEvery
  last: {
    /** Unix seconds of the latest attempt; absent before the first. */
    at?: number
    ok: boolean
    error?: string
    added: number
    total: number
    failed: number
    seconds: number
    last_ok?: number
  }
  running: boolean
  default_dir: string
  /** Backups are encrypted with age; recipient is the public key. */
  encrypted?: boolean
  recipient?: string
  /** False in a temporary session. */
  available: boolean
}

/** A named search-box query; every library filter can be written as one. */
export interface SavedSearch {
  name: string
  query: string
}

/** One email stored more than once; keep is the copy a merge keeps by default. */
export interface DuplicateGroup {
  key: string
  items: Email[]
  keep: string
}

export interface DuplicateSummary {
  groups: number
  /** Copies beyond the first in each group, and their total size. */
  extra: number
  extra_bytes: number
}

export interface Category {
  id: number
  /** A palette word ("red") for the built-in seven, "#rrggbb" for ones the user made. */
  color: string
  /** Empty until renamed (built-in only); the UI then shows the colour's own name. */
  name: string
  position: number
}

export interface EmailListParams {
  q?: string
  starred?: boolean
  unread?: boolean
  flagged?: boolean
  category?: string
  from?: string
  to?: string
  sort?: string
  order?: 'asc' | 'desc'
  limit?: number
  offset?: number
  group?: 'thread'
  /** Ask how many more a by:sound search would find (first page only). */
  sound_extra?: boolean
}

export interface EmailList {
  total: number
  limit: number
  offset: number
  items: Email[]
  /** With sound_extra: how many more by:sound would find, when any. */
  sound_extra?: number
}

export interface SearchSettings {
  /** The optional Japanese reading pack. */
  japanese: JapanesePack
}

/** State of the downloadable Japanese reading dictionary. */
export interface JapanesePack {
  /** False where nothing can be downloaded (the in-browser demo). */
  available: boolean
  installed: boolean
  version: string
  /** Download size in bytes. */
  size: number
  downloading: boolean
  /** Bytes received so far while downloading. */
  received: number
  /** Readings are being added to mail in the background. */
  indexing: boolean
  done: number
  total: number
  /** Messages that have a Japanese reading. */
  read: number
  error?: string
}

/** Coarse attachment grouping for the attachment browser's type filter. */
export const ATTACHMENT_KINDS = ['image', 'pdf', 'document', 'spreadsheet', 'archive', 'media', 'other'] as const
export type AttachmentKind = (typeof ATTACHMENT_KINDS)[number]

/** One attachment in the attachment browser, with enough of its message to link back. */
export interface AttachmentItem {
  email_sha256: string
  email_subject: string
  email_from: string
  /** Unix seconds; 0 when the message had no date. */
  sent_at: number
  /** Position in the message's attachments: the idx of attachmentURL. */
  index: number
  filename: string
  content_type: string
  size: number
  kind: AttachmentKind
  /** How many files a zip holds; absent for other files and unreadable zips. */
  entry_count?: number
  /** Files inside a zip whose names match the search (at most 20). */
  entry_matches?: ZipFile[]
  /** Every match inside the zip, including any past entry_matches. */
  entry_match_count?: number
}

/** A file inside a zip, as the attachment browser's search returns it. */
export interface ZipFile {
  name: string
  /** Position among the zip's files: the pos of zipEntryURL. */
  pos: number
  size: number
  encrypted: boolean
  /** Guessed from the name; absent for folders. */
  content_type?: string
}

/** One entry of a zip's table of contents. */
export interface ZipEntry extends ZipFile {
  dir: boolean
  compressed_size: number
  /** Wall-clock time stored in the archive ("2024-03-05T14:30:00", no zone). */
  modified?: string
  /** False when locked, too large or compressed in a way the server can't read. */
  openable: boolean
}

export interface ZipListing {
  entries: ZipEntry[]
  files: number
  dirs: number
  total_size: number
  /** Password-protected files. */
  encrypted: number
  /** More entries exist than were returned. */
  truncated: boolean
}

/** One part of an attachment read as text: a page, a slide, a sheet, or the whole file. */
export interface TextSection {
  kind?: 'page' | 'slide' | 'sheet'
  number?: number
  /** A sheet's name. */
  name?: string
  /** Missing when the page has no text, as in a scan. */
  text?: string
  /** A sheet's cells, instead of text. */
  rows?: string[][]
}

export interface AttachmentText {
  sections: TextSection[]
  /** The file holds more than the sections show. */
  truncated: boolean
}

export interface AttachmentListParams {
  /** Words in the file name, plus search filters (internal/store/attachmentquery.go). */
  q?: string
  kind?: AttachmentKind
  /** Matches anywhere in the sender. */
  sender?: string
  /** One exact From address (a contact's files). */
  sender_addr?: string
  from?: string
  to?: string
  sort?: 'name' | 'type' | 'size' | 'date' | 'sender'
  order?: 'asc' | 'desc'
  limit?: number
  offset?: number
}

export interface AttachmentList {
  total: number
  total_bytes: number
  /** Matches per kind, ignoring the kind filter. */
  kinds: Record<AttachmentKind, number>
  limit: number
  offset: number
  items: AttachmentItem[]
}

export interface PartInfo {
  index: number
  content_id?: string
  content_type: string
  filename?: string
  size: number
}

export interface PartsManifest {
  has_text: boolean
  has_html: boolean
  inlines: PartInfo[]
  attachments: PartInfo[]
}

// One message that failed a library verification.
export interface IntegrityProblem {
  sha256: string
  subject: string
  from: string
  status: 'changed' | 'missing' | 'unreadable'
  actual?: string
  error?: string
}

export interface IntegrityReport {
  started_at: string
  finished_at: string
  total: number
  unchanged: number
  changed: number
  missing: number
  unreadable: number
  problems: IntegrityProblem[]
  cancelled?: boolean
}

export interface IntegrityStatus {
  running: boolean
  done: number
  total: number
  last: IntegrityReport | null
}

export interface ImportStatus {
  id: string
  source_kind: string
  source_name: string
  status: 'queued' | 'running' | 'done' | 'error'
  total: number
  processed: number
  duplicates: number
  /** Left out because they were deleted with "don't bring back". */
  skipped: number
  errors: number
  started_at: string
  finished_at: string
}

/** Response of every endpoint that queues a background job. */
export interface JobStarted {
  import_id: string
  kind: string
}

export interface ImportEvent {
  type: 'step' | 'item' | 'done' | 'error'
  phase?: string
  path?: string
  sha256?: string
  duplicate?: boolean
  skipped?: boolean
  message?: string
  processed: number
  total: number
}

export interface S3ImportConfig {
  accessKeyId?: string
  secretAccessKey?: string
  sessionToken?: string
  region?: string
  bucket: string
  prefix?: string
  /** S3-compatible service URL (MinIO, R2, B2...); blank means AWS. */
  endpoint?: string
  pathStyle?: boolean
}

export interface IMAPImportConfig {
  profile_id?: number
  host: string
  port?: number
  username: string
  password: string
  /** How to sign in: a password (the default), or a Microsoft or Google account. */
  auth?: IMAPAuth
  /** A finished Microsoft or Google sign-in to use instead of a password. */
  oauth_login?: string
  /** Mailboxes to import; empty or absent means INBOX. */
  folders?: string[]
}

/** Providers the import form can sign in with instead of a password. */
export type OAuthProvider = 'microsoft' | 'google'

export type IMAPAuth = 'password' | OAuthProvider

/**
 * GET /api/imap/{provider}: whether this build offers the provider (Google
 * is an experiment, off unless LOCAL_EML_EXPERIMENTAL turns it on), can sign
 * in with it, and where its mailboxes are read.
 */
export interface OAuthInfo {
  /** Absent from servers older than Google sign-in, which offer Microsoft only. */
  enabled?: boolean
  configured: boolean
  /** The provider has a sign-in with a code typed on another device. */
  device?: boolean
  host: string
  port: number
}

/** A sign-in in progress (POST /api/imap/{provider}/login). */
export interface OAuthLogin {
  id: string
  provider?: OAuthProvider
  mode: 'browser' | 'device'
  status: 'pending' | 'done' | 'error'
  error?: string
  /** The account's address, once signed in. */
  email?: string
  /** Browser mode: the provider's page to open. */
  auth_url?: string
  /** Device mode: the code to type, and where. */
  user_code?: string
  verification_uri?: string
}

/** One folder an IMAP server lists. */
export interface IMAPFolder {
  name: string
  delim?: string
  /** RFC 6154 role, when the server marks one. */
  special?: 'sent' | 'drafts' | 'trash' | 'junk' | 'archive' | 'all' | 'flagged'
}

/** What the Scan button sends: a saved profile can lend its stored password. */
export type IMAPFolderScan = Omit<IMAPImportConfig, 'folders'>

export interface UpdateStatus {
  current: string
  latest?: string
  has_update: boolean
  release_url?: string
  notes?: string
  asset_name?: string
  can_install: boolean
  install_note?: string
  /** Package manager that installed this copy; the in-app updater is off then. */
  managed_by?: 'winget' | 'scoop' | 'homebrew' | 'aur' | 'deb' | 'rpm' | 'system'
  /** The command that updates this copy, when there is one. */
  update_command?: string
  error?: string
  /** Offline mode is on, so nothing was checked. */
  offline?: boolean
}

/** Where an in-app update install has got to (GET /api/update/progress). */
export interface UpdateProgress {
  phase: 'idle' | 'preparing' | 'downloading' | 'verifying' | 'installing' | 'restarting' | 'failed'
  from?: string
  to?: string
  /** Bytes of the new binary received so far, out of size. */
  received: number
  size: number
  error?: string
  /** Set for a failure the app explains itself: this version can't check the update's signature. */
  code?: 'unreadable_signature'
}

/** How the new-version banner behaves; kept on the server. */
export interface UpdateNotice {
  /** Check GitHub for a new release when the app opens. */
  auto_check: boolean
  /** A release tag the banner stays quiet about. */
  skipped?: string
  /** "Later" hides the banner until then (RFC 3339). */
  snoozed_until?: string
}

/** One message on /api/events. */
export interface MailEvent {
  type: 'ready' | 'new-mail' | 'closing'
  /** Job kind that added the mail, e.g. 'imap-sync'. */
  kind?: string
  import_id?: string
  added?: number
  /** On 'closing': the window title to take so the app can close this window. */
  title?: string
}

/**
 * Whether a profile's new mail is pushed by the server (IMAP IDLE): live,
 * still connecting, reconnecting after a drop, or not offered by the server.
 */
export type PushState = 'live' | 'connecting' | 'retrying' | 'unsupported'

export interface IMAPProfile {
  id: number
  name: string
  host: string
  port?: number
  username: string
  /** How the profile signs in. */
  auth: IMAPAuth
  /** Mailboxes imported; empty means INBOX. */
  folders: string[]
  sync_enabled: boolean
  last_synced_at?: number
  /** The server's folders as of the last scan or import. */
  known_folders?: IMAPFolder[]
  folders_scanned_at?: number
  has_password: boolean
  /** Absent when background sync isn't watching this profile. */
  push?: PushState
}

/** How revoking a deleted account's access went. */
export interface IMAPRevokeResult {
  /**
   * revoked; failed (offline, no network, or refused); shared (another
   * saved account signs in as the same login, so access was kept);
   * no_token (nothing stored to revoke with); unsupported.
   */
  revoke: 'revoked' | 'failed' | 'shared' | 'no_token' | 'unsupported'
  error?: string
}

export interface S3Profile {
  id: number
  name: string
  bucket: string
  prefix?: string
  region?: string
  access_key_id?: string
  endpoint?: string
  path_style?: boolean
}

export interface Stats {
  total_count: number
  total_bytes: number
  starred_count: number
  attachment_count: number
  undated_count: number
  unread_count: number
  spam_count: number
  phishing_count: number
  risky_count: number
  uncategorized_count: number
  per_year: { year: string; count: number }[]
  /** "2024-06" in the browser's time zone; months without mail are absent. */
  per_month: { month: string; count: number; bytes: number }[]
  /** heatmap[weekday][hour], weekday 0 = Sunday, browser's time zone. */
  heatmap: number[][]
  top_senders: { address: string; name: string; count: number }[]
  top_domains: { domain: string; count: number }[]
  per_category: { category_id: number; count: number }[]
  /** Decoded attachment bytes; base64 makes them about a third bigger inside the .eml. */
  attachment_bytes: number
  per_kind: { kind: AttachmentKind; count: number; bytes: number }[]
  largest: { sha256: string; subject: string; from: string; sent_at: number; size_bytes: number }[]
}

/** One address in the archive and what it holds with it. */
export interface Contact {
  address: string
  /** The display name seen most often; '' when the address never had one. */
  name: string
  /** Messages the address is on; from_count it sent, to_count it got (To or Cc). */
  count: number
  from_count: number
  to_count: number
  first_at: string
  last_at: string
  starred: boolean
}

export interface ContactListParams {
  q?: string
  starred?: boolean
  /** Only people the user sent mail to. */
  written_to?: boolean
  sort?: 'count' | 'name' | 'recent' | 'first'
  order?: 'asc' | 'desc'
  limit?: number
  offset?: number
}

export interface MyAddresses {
  addresses: string[]
  /** The list is the app's guess; nothing was saved yet. */
  guessed: boolean
  /** Likely own addresses not in the list, busiest first. */
  suggestions: Contact[]
}

export interface ContactList {
  total: number
  limit: number
  offset: number
  items: Contact[]
  /** The user's own addresses, hidden from the list. */
  me: string[]
  /** `me` is a guess: the user never chose. */
  me_guessed: boolean
}

export interface ContactDetail extends Contact {
  domain: string
  names: { name: string; count: number }[]
  /** Other addresses that mostly went by the same name. */
  related: Contact[]
  per_month: Stats['per_month']
  per_year: Stats['per_year']
  is_me: boolean
  attachment_count: number
  thread_count: number
}

/** The search clause that matches every message with an address. */
export function withClause(address: string): string {
  return `with:${address}`
}

export interface AppStats {
  memory_bytes: number
  heap_bytes: number
  /** Share of the whole machine (all cores) since the previous call. */
  cpu_percent: number
  num_cpu: number
  goroutines: number
  uptime_sec: number
  go_version: string
  version: string
  disk: {
    db_bytes: number
    eml_bytes: number
    eml_files: number
    logs_bytes: number
    free_bytes: number
    total_bytes: number
    measured_at: number
  } | null
}

// service: started by the service manager. temporary: throwaway folder,
// deleted on exit. normal: double-click or terminal run on the real library.
export type SessionMode = 'service' | 'temporary' | 'normal'

// Where the key for saved IMAP passwords lives; see internal/secret.
export type KeyStorage = 'keychain' | 'file' | 'keychain_unavailable' | ''

export interface SessionInfo {
  /** What the binary was built from: full git SHA and RFC 3339 build time. Empty in a dev build. */
  build?: { commit?: string; date?: string }
  mode: SessionMode
  temporary_launches: boolean
  /** In a temporary session: its mail is added to the library when it closes instead of deleted. */
  session_kept: boolean
  key_storage: KeyStorage
  /** The in-browser demo: no network, so IMAP, S3, backups, updates and MCP are off. */
  demo?: boolean
  /** The demo started empty for the visitor's own files, not the sample mailbox. */
  demo_own_files?: boolean
  /** The browser app: like the demo, but the library is kept in browser storage between visits. */
  web_app?: boolean
  /** Whether the database is read through a memory map: now, and from the next start. */
  database_mmap?: DatabaseMmap
  /** Offline mode: no IMAP, S3, update check or remote images. */
  offline?: OfflineMode
}

export interface OfflineMode {
  on: boolean
  /** Started with --offline or LOCAL_EML_OFFLINE, so the switch can't turn it off. */
  forced: boolean
}

export interface DatabaseMmap {
  /** What this run of the app uses. */
  active: boolean
  /** The Settings switch, applied when the app next starts. */
  saved: boolean
  /** LOCAL_EML_MMAP is set and decides instead of the switch. */
  from_env: boolean
}

export interface ReadTracking {
  enabled: boolean
  /** False until the user has turned it on once and chosen what existing mail becomes. */
  configured: boolean
}

export type BulkAction = 'read' | 'unread'

/** Messages grouped by the category they had before a bulk categorize. */
export interface PriorCategory {
  category_id: number | null
  sha256s: string[]
}

export interface BulkResult {
  affected: number
  /** read/unread: the messages whose state actually flipped. */
  changed?: string[]
  /** category: the messages it changed, by their earlier category. */
  previous?: PriorCategory[]
}

export type ReadTrackingExisting = 'read' | 'unread'

export interface RestoreSummary {
  emails: number
  categories: number
  settings: number
  imap_profiles: number
  s3_profiles: number
}

/** AI agent (MCP) access, as Settings > AI agents shows it. */
export interface MCPInfo {
  enabled: boolean
  /** Empty while access is off. */
  token: string
  /** The streamable HTTP endpoint, e.g. http://127.0.0.1:7878/mcp. */
  url: string
  /** This binary, for agents that start `local-eml mcp` themselves. */
  executable: string
  /** The server runs inside WSL, so Windows agents go through wsl.exe. */
  wsl: boolean
  tools: string[]
  /** Passwords, keys and tokens are masked in what agents read. */
  mask_secrets: boolean
}

/** A non-2xx answer from the server. The message keeps the old "status text: body" shape. */
export class ApiError extends Error {
  constructor(readonly status: number, message: string) {
    super(message)
  }
}

async function okOrThrow(res: Response): Promise<void> {
  if (res.status === 401) locked.value = true
  if (!res.ok) {
    const text = await res.text().catch(() => '')
    throw new ApiError(res.status, `${res.status} ${res.statusText}: ${text}`)
  }
}

async function jsonOrThrow<T>(res: Response): Promise<T> {
  await okOrThrow(res)
  return res.json()
}

async function textOrThrow(res: Response): Promise<string> {
  await okOrThrow(res)
  return res.text()
}

function jsonBody(method: 'POST' | 'PUT', body: unknown): RequestInit {
  return {
    method,
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(body),
  }
}

/** Query string for a listing: unset filters are left out, true is sent as 1. */
function listQuery(params: object): URLSearchParams {
  const qs = new URLSearchParams()
  for (const [k, v] of Object.entries(params)) {
    if (v === undefined || v === '' || v === false) continue
    qs.set(k, v === true ? '1' : String(v))
  }
  return qs
}

export const api = {
  getSession() {
    return fetch(API_ROOT + '/api/session').then(jsonOrThrow<SessionInfo>)
  },

  setTemporaryLaunches(enabled: boolean) {
    return fetch(API_ROOT + '/api/session/temporary-launches', jsonBody('PUT', { enabled })).then(okOrThrow)
  },

  setDatabaseMmap(enabled: boolean) {
    return fetch(API_ROOT + '/api/session/database-mmap', jsonBody('PUT', { enabled })).then(okOrThrow)
  },

  setOffline(enabled: boolean) {
    return fetch(API_ROOT + '/api/session/offline', jsonBody('PUT', { enabled })).then(okOrThrow)
  },

  setKeepSession(keep: boolean) {
    return fetch(API_ROOT + '/api/session/keep', jsonBody('PUT', { keep })).then(okOrThrow)
  },

  getMCP() {
    return fetch(API_ROOT + '/api/mcp').then(jsonOrThrow<MCPInfo>)
  },

  setMCP(enabled: boolean) {
    return fetch(API_ROOT + '/api/mcp', jsonBody('PUT', { enabled })).then(jsonOrThrow<MCPInfo>)
  },

  setMCPMaskSecrets(on: boolean) {
    return fetch(API_ROOT + '/api/mcp', jsonBody('PUT', { mask_secrets: on })).then(jsonOrThrow<MCPInfo>)
  },

  rotateMCPToken() {
    return fetch(API_ROOT + '/api/mcp/token', { method: 'POST' }).then(jsonOrThrow<MCPInfo>)
  },

  wipeData() {
    return fetch(API_ROOT + '/api/data/wipe', { method: 'POST' }).then(jsonOrThrow<{ emails: number }>)
  },

  getSearchSettings() {
    return fetch(API_ROOT + '/api/search-settings').then(jsonOrThrow<SearchSettings>)
  },

  installJapanesePack() {
    return fetch(API_ROOT + '/api/search/japanese', { method: 'POST' }).then(jsonOrThrow<JapanesePack>)
  },

  cancelJapanesePack() {
    return fetch(API_ROOT + '/api/search/japanese/download', { method: 'DELETE' }).then(jsonOrThrow<JapanesePack>)
  },

  removeJapanesePack() {
    return fetch(API_ROOT + '/api/search/japanese', { method: 'DELETE' }).then(jsonOrThrow<JapanesePack>)
  },

  listEmails(params: EmailListParams = {}) {
    return fetch(`${API_ROOT}/api/emails?${listQuery(params)}`).then(jsonOrThrow<EmailList>)
  },

  /** How many more a by:sound search would find. Asked after the list is
   * shown, so the results don't wait for this second search. */
  soundExtra(params: EmailListParams = {}) {
    return fetch(`${API_ROOT}/api/emails/sound-extra?${listQuery(params)}`).then(jsonOrThrow<{ extra: number }>)
  },

  setStarred(sha: string, starred: boolean) {
    return fetch(`${API_ROOT}/api/emails/${sha}/star`, { method: starred ? 'PUT' : 'DELETE' }).then(okOrThrow)
  },

  setRead(sha: string, read: boolean) {
    return fetch(`${API_ROOT}/api/emails/${sha}/read`, { method: read ? 'PUT' : 'DELETE' }).then(okOrThrow)
  },

  getReadTracking() {
    return fetch(API_ROOT + '/api/read-tracking').then(jsonOrThrow<ReadTracking>)
  },

  /** `existing` relabels every current message; only sent on the first enable. */
  setReadTracking(enabled: boolean, existing?: ReadTrackingExisting) {
    return fetch(API_ROOT + '/api/read-tracking', jsonBody('PUT', { enabled, existing })).then(jsonOrThrow<ReadTracking>)
  },

  /** Empty flag clears it. */
  setFlag(sha: string, flag: EmailFlag) {
    const url = `${API_ROOT}/api/emails/${sha}/flag`
    return fetch(url, flag ? jsonBody('PUT', { flag }) : { method: 'DELETE' }).then(okOrThrow)
  },

  listAttachments(params: AttachmentListParams = {}) {
    return fetch(`${API_ROOT}/api/attachments?${listQuery(params)}`).then(jsonOrThrow<AttachmentList>)
  },

  listContacts(params: ContactListParams = {}) {
    return fetch(`${API_ROOT}/api/contacts?${listQuery(params)}`).then(jsonOrThrow<ContactList>)
  },

  getContact(address: string) {
    const tz = -new Date().getTimezoneOffset()
    const qs = new URLSearchParams({ address, tz_offset: String(tz) })
    return fetch(`${API_ROOT}/api/contacts/one?${qs}`).then(jsonOrThrow<ContactDetail>)
  },

  setContactStarred(address: string, starred: boolean) {
    return fetch(API_ROOT + '/api/contacts/star', jsonBody('PUT', { address, starred })).then(okOrThrow)
  },

  getMyAddresses() {
    return fetch(API_ROOT + '/api/contacts/me').then(jsonOrThrow<MyAddresses>)
  },

  /** Replaces the user's own addresses (hidden from the contact list). */
  setMyAddresses(addresses: string[]) {
    return fetch(API_ROOT + '/api/contacts/me', jsonBody('PUT', { addresses })).then(okOrThrow)
  },

  /** Files every message with the address under a category; null clears it. */
  setContactCategory(address: string, categoryId: number | null) {
    return fetch(API_ROOT + '/api/contacts/category', jsonBody('POST', { address, category_id: categoryId }))
      .then(jsonOrThrow<{ affected: number }>)
  },

  getStats() {
    const tz = -new Date().getTimezoneOffset()
    return fetch(`${API_ROOT}/api/stats?tz_offset=${tz}`).then(jsonOrThrow<Stats>)
  },
  getAppStats() {
    return fetch(API_ROOT + '/api/stats/app').then(jsonOrThrow<AppStats>)
  },

  listCategories() {
    return fetch(API_ROOT + '/api/categories').then(jsonOrThrow<Category[]>)
  },

  renameCategory(id: number, name: string) {
    return fetch(`${API_ROOT}/api/categories/${id}`, jsonBody('PUT', { name })).then(jsonOrThrow<Category>)
  },

  /** Adds a user category. 409 when the colour is taken or the list is full. */
  createCategory(name: string, color: string) {
    return fetch(API_ROOT + '/api/categories', jsonBody('POST', { name, color })).then(jsonOrThrow<Category>)
  },

  /** Removes a user category; `affected` is how many emails lost it. Built-ins answer 409. */
  deleteCategory(id: number) {
    return fetch(`${API_ROOT}/api/categories/${id}`, { method: 'DELETE' }).then(jsonOrThrow<{ affected: number }>)
  },

  setCategory(sha: string, categoryId: number | null) {
    const url = categoryId === null
      ? `${API_ROOT}/api/emails/${sha}/category`
      : `${API_ROOT}/api/emails/${sha}/category/${categoryId}`
    return fetch(url, { method: categoryId === null ? 'DELETE' : 'PUT' }).then(okOrThrow)
  },

  getEmail(sha: string) {
    return fetch(`${API_ROOT}/api/emails/${sha}`).then(jsonOrThrow<EmailDetailInfo>)
  },

  getFolders() {
    return fetch(`${API_ROOT}/api/folders`).then(jsonOrThrow<FolderTree>)
  },

  getThread(sha: string) {
    return fetch(`${API_ROOT}/api/emails/${sha}/thread`).then(jsonOrThrow<{ items: Email[] }>)
  },

  bulkEmails(action: BulkAction, sha256s: string[], threads = false) {
    return fetch(API_ROOT + '/api/emails/bulk', jsonBody('POST', { action, sha256s, threads }))
      .then(jsonOrThrow<BulkResult>)
  },

  /** Deletes emails; with block, later imports and syncs skip them. */
  bulkDelete(sha256s: string[], block: boolean, threads = false) {
    return fetch(API_ROOT + '/api/emails/bulk', jsonBody('POST', { action: 'delete', sha256s, threads, block }))
      .then(jsonOrThrow<BulkResult>)
  },

  /** How many deleted emails imports skip. */
  getBlockedEmails() {
    return fetch(API_ROOT + '/api/blocked-emails').then(jsonOrThrow<{ count: number }>)
  },

  /** Lets imports bring every blocked email back. */
  clearBlockedEmails() {
    return fetch(API_ROOT + '/api/blocked-emails', { method: 'DELETE' }).then(jsonOrThrow<{ count: number }>)
  },

  /** Bulk-assign one category; null clears it. */
  bulkSetCategory(sha256s: string[], categoryId: number | null, threads = false) {
    return fetch(API_ROOT + '/api/emails/bulk', jsonBody('POST', { action: 'category', sha256s, threads, category_id: categoryId }))
      .then(jsonOrThrow<BulkResult>)
  },

  /** A bulk read/unread/category on every message the folder lists. */
  bulkFolder(folderId: number, action: 'read' | 'unread' | 'category', categoryId: number | null = null) {
    return fetch(API_ROOT + '/api/emails/bulk', jsonBody('POST', { action, folder_id: folderId, category_id: categoryId }))
      .then(jsonOrThrow<BulkResult>)
  },

  /** Renames a folder (or a whole account or file) in the folder view; "" resets. */
  renameFolder(folderId: number, label: string) {
    return fetch(`${API_ROOT}/api/folders/${folderId}/label`, jsonBody('PUT', { label })).then(okOrThrow)
  },

  /** Removes an imported folder and the mail only it holds from the library. */
  deleteFolder(folderId: number) {
    return fetch(`${API_ROOT}/api/folders/${folderId}`, { method: 'DELETE' })
      .then(jsonOrThrow<{ deleted: number, kept: number, folders: number }>)
  },

  listDuplicates(limit: number, offset: number) {
    const qs = new URLSearchParams({ limit: String(limit), offset: String(offset) })
    return fetch(`${API_ROOT}/api/duplicates?${qs}`)
      .then(jsonOrThrow<{ summary: DuplicateSummary; groups: DuplicateGroup[] }>)
  },

  mergeDuplicates(body: { all: true } | { groups: { group: string; keep?: string }[] }) {
    return fetch(API_ROOT + '/api/duplicates/merge', jsonBody('POST', body)).then(jsonOrThrow<{ removed: number }>)
  },

  deleteEmail(sha: string) {
    return fetch(`${API_ROOT}/api/emails/${sha}`, { method: 'DELETE' }).then(okOrThrow)
  },

  indexEmail(sha: string) {
    return fetch(`${API_ROOT}/api/emails/${sha}/index`, { method: 'POST' })
      .then(jsonOrThrow<{ sha256: string; email_id: number; duplicate: boolean }>)
  },

  getSignature(sha: string) {
    return fetch(`${API_ROOT}/api/emails/${sha}/signature`).then(jsonOrThrow<SignatureCheck>)
  },

  getParts(sha: string) {
    return fetch(`${API_ROOT}/api/emails/${sha}/parts`).then(jsonOrThrow<PartsManifest>)
  },

  htmlURL: (sha: string, remote = false, lang = 'en') =>
    `${API_ROOT}/api/emails/${sha}/html?lang=${encodeURIComponent(lang)}${remote ? '&remote=1' : ''}`,
  /** inline: serve for display in the page rather than as a download. */
  attachmentURL: (sha: string, idx: number, inline = false) =>
    `${API_ROOT}/api/emails/${sha}/attachments/${idx}${inline ? '?inline=1' : ''}`,

  /** One file inside a zip attachment, served like an attachment of its own. */
  zipEntryURL: (sha: string, idx: number, pos: number, inline = false) =>
    `${API_ROOT}/api/emails/${sha}/attachments/${idx}/entries/${pos}${inline ? '?inline=1' : ''}`,

  getText(sha: string) {
    return fetch(`${API_ROOT}/api/emails/${sha}/text`).then(textOrThrow)
  },

  /** The sanitized HTML body, as the viewer's frame loads it from htmlURL. */
  getHTML(sha: string, remote = false, lang = 'en') {
    return fetch(api.htmlURL(sha, remote, lang)).then(textOrThrow)
  },

  getRaw(sha: string) {
    return fetch(`${API_ROOT}/api/emails/${sha}/raw`).then(textOrThrow)
  },

  /** The original .eml, served as an attachment named after the subject. */
  rawDownloadURL: (sha: string) => `${API_ROOT}/api/emails/${sha}/raw?download=1`,

  /** The original .eml as a response whose body can be streamed. */
  async fetchRaw(sha: string) {
    const res = await fetch(`${API_ROOT}/api/emails/${sha}/raw`)
    await okOrThrow(res)
    return res
  },

  /** The file at an attachmentURL or zipEntryURL, as text. */
  getFileText(url: string) {
    return fetch(url).then(textOrThrow)
  },

  /** A zip attachment's file list. Rejects with status 422 when unreadable. */
  getZipEntries(sha: string, idx: number) {
    return fetch(`${API_ROOT}/api/emails/${sha}/attachments/${idx}/entries`).then(jsonOrThrow<ZipListing>)
  },

  /**
   * The words of the PDF, Office or Hangul file at an attachmentURL or
   * zipEntryURL. Rejects with status 423
   * when it is password-protected and 413 when it is too large to read.
   */
  readFileText(url: string, signal?: AbortSignal) {
    return fetch(`${url}/text`, { signal }).then(jsonOrThrow<AttachmentText>)
  },

  /** The file at an attachmentURL or zipEntryURL, as bytes. */
  async getFileBytes(url: string): Promise<Uint8Array> {
    const res = await fetch(url)
    await okOrThrow(res)
    return new Uint8Array(await res.arrayBuffer())
  },

  upload(files: File[]) {
    const fd = new FormData()
    for (const f of files) fd.append('file', f, f.name)
    // A picked folder's files carry their path inside it, which the folder
    // view keeps as folders. Sent only when every file has one, in order.
    const dirs = files.map((f) => f.webkitRelativePath?.split('/').slice(0, -1).join('/') ?? '')
    if (files.length > 1 && dirs.every((d) => d)) for (const d of dirs) fd.append('dir', d)
    return fetch(API_ROOT + '/api/imports', { method: 'POST', body: fd }).then(jsonOrThrow<JobStarted>)
  },

  uploadS3(cfg: S3ImportConfig) {
    return fetch(API_ROOT + '/api/imports/s3', jsonBody('POST', cfg)).then(jsonOrThrow<JobStarted>)
  },

  uploadImap(cfg: IMAPImportConfig) {
    return fetch(API_ROOT + '/api/imports/imap', jsonBody('POST', cfg)).then(jsonOrThrow<JobStarted>)
  },

  resync() {
    return fetch(API_ROOT + '/api/imports/resync', { method: 'POST' }).then(jsonOrThrow<JobStarted & { total: number }>)
  },

  importStatus(id: string) {
    return fetch(`${API_ROOT}/api/imports/${id}`).then(jsonOrThrow<ImportStatus>)
  },

  importEventSource(id: string): EventSource {
    return new EventSource(`${API_ROOT}/api/imports/${id}/events`)
  },

  /** Live "new mail came in" stream; see useMailEvents. */
  mailEventSource(): EventSource {
    return new EventSource(API_ROOT + '/api/events')
  },

  listIMAPProfiles() {
    return fetch(API_ROOT + '/api/imap/profiles').then(jsonOrThrow<IMAPProfile[]>)
  },

  saveIMAPProfile(
    p: Pick<IMAPProfile, 'name' | 'host' | 'port' | 'username' | 'folders'> & {
      sync_enabled?: boolean
      auth?: IMAPAuth
      oauth_login?: string
    },
  ) {
    return fetch(API_ROOT + '/api/imap/profiles', jsonBody('POST', p)).then(jsonOrThrow<IMAPProfile>)
  },

  listIMAPFolders(cfg: IMAPFolderScan) {
    return fetch(API_ROOT + '/api/imap/folders', jsonBody('POST', cfg)).then(jsonOrThrow<{ folders: IMAPFolder[] }>)
  },

  deleteIMAPProfile(id: number) {
    return fetch(`${API_ROOT}/api/imap/profiles/${id}`, { method: 'DELETE' }).then(okOrThrow)
  },

  /**
   * Deletes a saved account after asking its provider (Google) to end
   * Local Eml's access. The account is deleted whatever the provider says;
   * the reply tells how the revoke went.
   */
  deleteIMAPProfileAndRevoke(id: number) {
    return fetch(`${API_ROOT}/api/imap/profiles/${id}?revoke=1`, { method: 'DELETE' }).then(
      jsonOrThrow<IMAPRevokeResult>,
    )
  },

  getIMAPSyncInterval() {
    return fetch(API_ROOT + '/api/imap/sync-interval').then(jsonOrThrow<{ seconds: number }>)
  },

  setIMAPSyncInterval(seconds: number) {
    return fetch(API_ROOT + '/api/imap/sync-interval', jsonBody('PUT', { seconds })).then(okOrThrow)
  },

  oauthInfo(provider: OAuthProvider) {
    return fetch(`${API_ROOT}/api/imap/${provider}`).then(jsonOrThrow<OAuthInfo>)
  },

  startOAuthLogin(provider: OAuthProvider, mode: 'browser' | 'device', loginHint?: string) {
    return fetch(`${API_ROOT}/api/imap/${provider}/login`, jsonBody('POST', { mode, login_hint: loginHint })).then(
      jsonOrThrow<OAuthLogin>,
    )
  },

  oauthLogin(provider: OAuthProvider, id: string) {
    return fetch(`${API_ROOT}/api/imap/${provider}/login/${encodeURIComponent(id)}`).then(jsonOrThrow<OAuthLogin>)
  },

  /** Finishes a browser sign-in from the address of the page the provider
   *  sent the browser back to, when that page couldn't load (Local Eml on
   *  another computer). */
  completeOAuthLogin(provider: OAuthProvider, id: string, address: string) {
    return fetch(`${API_ROOT}/api/imap/${provider}/login/${encodeURIComponent(id)}/complete`, {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ address }),
    }).then(jsonOrThrow<OAuthLogin>)
  },

  cancelOAuthLogin(provider: OAuthProvider, id: string) {
    return fetch(`${API_ROOT}/api/imap/${provider}/login/${encodeURIComponent(id)}`, { method: 'DELETE' }).then(
      okOrThrow,
    )
  },

  syncIMAPProfile(id: number) {
    return fetch(`${API_ROOT}/api/imap/profiles/${id}/sync`, { method: 'POST' }).then(okOrThrow)
  },

  /** Jobs of one kind that finished at or after `since` (Unix seconds), oldest first. */
  listFinishedImports(kind: string, since: number) {
    const qs = new URLSearchParams({ kind, since: String(since) })
    return fetch(`${API_ROOT}/api/imports?${qs}`).then(jsonOrThrow<ImportStatus[]>)
  },

  listS3Profiles() {
    return fetch(API_ROOT + '/api/s3/profiles').then(jsonOrThrow<S3Profile[]>)
  },

  saveS3Profile(p: Omit<S3Profile, 'id'>) {
    return fetch(API_ROOT + '/api/s3/profiles', jsonBody('POST', p)).then(jsonOrThrow<S3Profile>)
  },

  deleteS3Profile(id: number) {
    return fetch(`${API_ROOT}/api/s3/profiles/${id}`, { method: 'DELETE' }).then(okOrThrow)
  },

  exportZipURL: () => API_ROOT + '/api/exports/zip',
  /** Form-post target for a selection or search export (see useSelectionExport). */
  exportSelectionURL: () => API_ROOT + '/api/exports/selection',

  listSavedSearches() {
    return fetch(API_ROOT + '/api/saved-searches').then(jsonOrThrow<SavedSearch[]>)
  },

  /** Replaces the whole list; the server returns it as stored. */
  saveSavedSearches(list: SavedSearch[]) {
    return fetch(API_ROOT + '/api/saved-searches', jsonBody('PUT', list)).then(jsonOrThrow<SavedSearch[]>)
  },

  getIntegrity() {
    return fetch(API_ROOT + '/api/integrity').then(jsonOrThrow<IntegrityStatus>)
  },

  verifyLibrary() {
    return fetch(API_ROOT + '/api/integrity/verify', { method: 'POST' }).then(jsonOrThrow<IntegrityStatus>)
  },

  getBackup() {
    return fetch(API_ROOT + '/api/backup').then(jsonOrThrow<BackupState>)
  },

  saveBackup(cfg: { dir: string; every: BackupEvery }) {
    return fetch(API_ROOT + '/api/backup', jsonBody('PUT', cfg)).then(jsonOrThrow<BackupState>)
  },

  runBackup() {
    return fetch(API_ROOT + '/api/backup/run', { method: 'POST' }).then(okOrThrow)
  },

  /** recovery_key is set only when a new key was made; show it once. */
  enableBackupEncryption(passphrase: string) {
    return fetch(API_ROOT + '/api/backup/encryption', jsonBody('POST', { passphrase }))
      .then(jsonOrThrow<{ recovery_key: string; recipient: string }>)
  },

  disableBackupEncryption() {
    return fetch(API_ROOT + '/api/backup/encryption', { method: 'DELETE' }).then(okOrThrow)
  },

  /** Whether the server can open the OS folder window for the person at this computer. */
  folderPickerState() {
    return fetch(API_ROOT + '/api/folder-picker').then(jsonOrThrow<{ available: boolean }>)
  },

  /** Opens the OS folder window and waits; null when the person closes it. */
  async pickFolder(title: string, start = '') {
    const r = await fetch(API_ROOT + '/api/folder-picker', jsonBody('POST', { title, start }))
    if (r.status === 204) return null
    return (await jsonOrThrow<{ path: string }>(r)).path
  },

  /** What a backup folder holds, so the restore form asks for a passphrase only when needed. */
  inspectBackupFolder(dir: string) {
    return fetch(API_ROOT + '/api/restore/folder/inspect', jsonBody('POST', { dir }))
      .then(jsonOrThrow<{ kind: BackupFolderKind; messages: number }>)
  },

  /** Restores a backup folder, encrypted (passphrase or recovery key) or plain. */
  restoreBackupFolder(req: { dir: string; passphrase?: string; recovery_key?: string }) {
    return fetch(API_ROOT + '/api/restore/folder', jsonBody('POST', req))
      .then(jsonOrThrow<{ import_id: string; kind: string }>)
  },

  restoreBackup(file: File) {
    const form = new FormData()
    form.append('file', file)
    return fetch(API_ROOT + '/api/restore', { method: 'POST', body: form }).then(jsonOrThrow<RestoreSummary>)
  },

  exportS3(cfg: S3ImportConfig) {
    return fetch(API_ROOT + '/api/exports/s3', jsonBody('POST', cfg)).then(jsonOrThrow<{ export_id: string; kind: string }>)
  },

  checkUpdate(force = false) {
    return fetch(`${API_ROOT}/api/update/check${force ? '?force=1' : ''}`).then(jsonOrThrow<UpdateStatus>)
  },

  /** Starts the install and answers at once; poll updateProgress after. */
  installUpdate() {
    return fetch(API_ROOT + '/api/update/install', { method: 'POST' }).then(jsonOrThrow<UpdateProgress>)
  },

  updateProgress() {
    return fetch(API_ROOT + '/api/update/progress', { cache: 'no-store' }).then(jsonOrThrow<UpdateProgress>)
  },

  getUpdateNotice() {
    return fetch(API_ROOT + '/api/update/notice').then(jsonOrThrow<UpdateNotice>)
  },

  putUpdateNotice(n: UpdateNotice) {
    return fetch(API_ROOT + '/api/update/notice', jsonBody('PUT', n)).then(jsonOrThrow<UpdateNotice>)
  },

  async cancelJob(id: string): Promise<void> {
    const res = await fetch(`${API_ROOT}/api/jobs/${id}`, { method: 'DELETE' })
    // Already finished and forgotten: nothing left to cancel, not an error.
    if (res.status === 404) return
    await okOrThrow(res)
  },
}
