package server

import (
	"context"
	"net/http"
	"sync"
	"sync/atomic"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"

	"github.com/hwhang0917/local-eml/internal/exporter"
	"github.com/hwhang0917/local-eml/internal/importer"
	"github.com/hwhang0917/local-eml/internal/mailauth"
	"github.com/hwhang0917/local-eml/internal/secret"
	"github.com/hwhang0917/local-eml/internal/store"
)

type Server struct {
	Store     *store.Store
	Importer  *importer.Importer
	Exporter  *exporter.Exporter
	Hub       *importer.Hub
	Canceller *importer.Canceller
	Secret    *secret.Encryptor
	Version   string
	// Commit is the full git SHA the binary was built from, and BuiltAt when
	// it was built. Either is empty in a dev build; Settings → About shows them.
	Commit  string
	BuiltAt time.Time
	// Token is the session token every API request must present; see auth.go.
	// Port is the port this server listens on, which names the cookie.
	Token string
	Port  int
	// RunningInteractive is true when this process was launched from a terminal
	// rather than by a service manager. Self-update needs the service manager
	// to bring us back up after we exit, so it is gated on this flag.
	RunningInteractive bool
	// TemporarySession is true when the data folder is a throwaway one that
	// is deleted on exit.
	TemporarySession bool
	// TempSessionDir is that throwaway folder, where the "keep this session"
	// mark is written (see tempsession.SetKeep). Empty outside one.
	TempSessionDir string
	// PrefsFile is the launch-preferences file in the persistent data folder,
	// even during a temporary session, so the switch can be turned back off.
	PrefsFile string
	// Demo is the in-browser demo (LOCAL_EML_DEMO=1): there is no network,
	// so IMAP, S3, backups, updates and MCP are refused; see demo.go.
	Demo bool
	// DemoOwnFiles is the demo started empty for the visitor's own files
	// rather than with the sample mailbox; it only changes the banner.
	DemoOwnFiles bool
	// WebApp is the browser app (LOCAL_EML_DEMO=app): demo refusals apply,
	// but the library is kept in browser storage between visits, so the UI
	// warns that the browser may still delete it.
	WebApp bool
	// MmapActive says the database was opened with a memory map, and
	// MmapFromEnv that LOCAL_EML_MMAP decided it, so the Settings switch
	// can't. The switch itself is prefs.DatabaseMmapOff, read at startup.
	MmapActive  bool
	MmapFromEnv bool

	// Background IMAP poll state; see StartIMAPSyncer / SetIMAPSyncInterval.
	syncIntervalNs atomic.Int64
	syncIntervalCh chan time.Duration

	// IMAP IDLE push; see idle.go. idleRunner replaces the real watcher in
	// tests.
	idle       idleWatchers
	idleKick   chan struct{}
	idleRunner func(ctx context.Context, cfg importer.IMAPConfig, onChange func(), onState func(importer.IdleState)) error
	// Microsoft and Google sign-ins in progress and each profile's current
	// access token; see oauth_login.go.
	oauthLogins oauthLoginSet
	oauthTokens oauthTokenCache
	// listFolders replaces importer.ListIMAPFolders in tests.
	listFolders func(cfg importer.IMAPConfig) ([]store.IMAPFolder, error)

	// mail tells open tabs that new mail came in; see mail_events.go.
	mail mailFeed

	// Sign-in codes already spent; see auth.go.
	codes usedCodes

	// One OS folder window at a time; see handlers_folderpick.go.
	folderPickMu sync.Mutex

	// Automatic folder backups; see backup.go.
	backup backupRunner

	// Recently parsed messages, shared by the viewer's requests; see envcache.go.
	envs envCache

	// Library verification; see handlers_integrity.go.
	integrity integrityRun

	// The optional Japanese reading pack; see handlers_japanese.go.
	japanese japaneseRun

	// MCPFile holds the AI-agent switch and token (see package mcpconf);
	// empty disables agent access entirely.
	MCPFile string
	mcp     mcpState

	// Running IMAP and S3 jobs, stopped when Offline mode turns on; see
	// offline.go.
	netJobs sync.Map
}

func (s *Server) Router() http.Handler {
	if s.Token == "" {
		panic("server: Token must be set; an API without one is open to every local process")
	}
	r := chi.NewRouter()
	r.Use(middleware.Recoverer)
	r.Use(middleware.RequestID)
	r.Use(securityHeaders)
	r.Use(loopbackGuard)

	r.Get("/healthz", s.handleHealth)
	r.Get(AuthPath, s.handleAuth)
	r.Post(AuthPath, s.handleAuthForm)
	r.With(s.demoGuard).Handle(MCPPath, s.mcpHandler())

	r.Route("/api", func(api chi.Router) {
		api.Use(s.requireToken)
		api.Use(s.demoGuard)
		// JSON only: a 500-row Library page is ~300 kB raw, ~40 kB gzipped,
		// and it sits on the first paint path. Event streams, attachments
		// and raw .eml downloads keep their own encoding.
		api.Use(middleware.Compress(5, "application/json"))
		api.Post("/imports", s.handleImportUpload)
		api.With(offlineGuard).Post("/imports/s3", s.handleImportS3)
		api.With(offlineGuard).Post("/imports/imap", s.handleImportImap)
		api.Post("/imports/resync", s.handleResync)
		api.Get("/integrity", s.handleGetIntegrity)
		api.Post("/integrity/verify", s.handleVerifyIntegrity)
		api.Get("/imports", s.handleListFinishedImports)
		api.Get("/imports/{id}", s.handleImportStatus)
		api.Get("/imports/{id}/events", s.handleImportEvents)
		api.Get("/emails", s.handleListEmails)
		api.Get("/emails/sound-extra", s.handleSoundExtra)
		api.Post("/emails/bulk", s.handleBulkEmails)
		api.Get("/blocked-emails", s.handleGetBlockedEmails)
		api.Delete("/blocked-emails", s.handleClearBlockedEmails)
		api.Get("/duplicates", s.handleListDuplicates)
		api.Post("/duplicates/merge", s.handleMergeDuplicates)
		api.Get("/emails/{sha}", s.handleGetEmail)
		api.Get("/emails/{sha}/thread", s.handleEmailThread)
		api.Get("/emails/{sha}/raw", s.handleEmailRaw)
		api.Get("/emails/{sha}/parts", s.handleEmailParts)
		api.Get("/emails/{sha}/signature", s.handleEmailSignature)
		api.Get("/emails/{sha}/text", s.handleEmailText)
		api.Get("/emails/{sha}/html", s.handleEmailHTML)
		api.Get("/emails/{sha}/cid/{cid}", s.handleEmailCID)
		api.Get("/emails/{sha}/inline/{n}", s.handleEmailInlineImage)
		api.Get("/emails/{sha}/attachments/{idx}", s.handleEmailAttachment)
		api.Get("/emails/{sha}/attachments/{idx}/entries", s.handleZipEntries)
		api.Get("/emails/{sha}/attachments/{idx}/entries/{pos}", s.handleZipEntry)
		api.Get("/emails/{sha}/attachments/{idx}/entries/{pos}/text", s.handleZipEntryText)
		api.Get("/emails/{sha}/attachments/{idx}/text", s.handleAttachmentText)
		api.Delete("/emails/{sha}", s.handleDeleteEmail)
		api.Post("/emails/{sha}/index", s.handleIndexEmail)
		api.Put("/emails/{sha}/star", s.handleStarEmail)
		api.Delete("/emails/{sha}/star", s.handleUnstarEmail)
		api.Put("/emails/{sha}/read", s.handleReadEmail)
		api.Delete("/emails/{sha}/read", s.handleUnreadEmail)
		api.Put("/emails/{sha}/flag", s.handleFlagEmail)
		api.Delete("/emails/{sha}/flag", s.handleUnflagEmail)
		api.Put("/emails/{sha}/category/{id}", s.handleSetEmailCategory)
		api.Delete("/emails/{sha}/category", s.handleClearEmailCategory)

		api.Get("/imap/profiles", s.handleListIMAPProfiles)
		api.Post("/imap/profiles", s.handleSaveIMAPProfile)
		api.Delete("/imap/profiles/{id}", s.handleDeleteIMAPProfile)
		api.With(offlineGuard).Post("/imap/profiles/{id}/sync", s.handleSyncIMAPProfile)
		api.With(offlineGuard).Post("/imap/folders", s.handleListIMAPFolders)
		for _, p := range mailauth.Providers {
			api.Get("/imap/"+p.ID, s.handleOAuthInfo(p))
			api.With(offlineGuard).Post("/imap/"+p.ID+"/login", s.handleOAuthLogin(p))
			api.Get("/imap/"+p.ID+"/login/{id}", s.handleOAuthLoginStatus(p))
			api.Delete("/imap/"+p.ID+"/login/{id}", s.handleOAuthLoginCancel(p))
			api.With(offlineGuard).Post("/imap/"+p.ID+"/login/{id}/complete", s.handleOAuthLoginComplete(p))
		}
		api.Get("/imap/sync-interval", s.handleGetSyncInterval)
		api.Put("/imap/sync-interval", s.handlePutSyncInterval)

		api.Get("/s3/profiles", s.handleListS3Profiles)
		api.Post("/s3/profiles", s.handleSaveS3Profile)
		api.Delete("/s3/profiles/{id}", s.handleDeleteS3Profile)

		api.Get("/events", s.handleMailEvents)

		api.Get("/attachments", s.handleListAttachments)

		api.Get("/contacts", s.handleListContacts)
		api.Get("/contacts/one", s.handleGetContact)
		api.Put("/contacts/star", s.handleStarContact)
		api.Get("/contacts/me", s.handleGetMyAddresses)
		api.Put("/contacts/me", s.handlePutMyAddresses)
		api.Post("/contacts/category", s.handleContactCategory)

		api.Get("/stats", s.handleStats)
		api.Get("/stats/app", s.handleAppStats)

		api.Get("/folders", s.handleFolderTree)
		api.Put("/folders/{id}/label", s.handleRenameFolder)
		api.Delete("/folders/{id}", s.handleDeleteFolder)
		api.Get("/categories", s.handleListCategories)
		api.Post("/categories", s.handleCreateCategory)
		api.Put("/categories/{id}", s.handleRenameCategory)
		api.Delete("/categories/{id}", s.handleDeleteCategory)

		api.Get("/exports/zip", s.handleExportZip)
		api.With(offlineGuard).Post("/exports/s3", s.handleExportS3)
		api.Get("/backup", s.handleGetBackup)
		api.Put("/backup", s.handlePutBackup)
		api.Post("/backup/run", s.handleRunBackup)
		api.Post("/backup/encryption", s.handleEnableBackupEncryption)
		api.Delete("/backup/encryption", s.handleDisableBackupEncryption)
		api.Get("/folder-picker", s.handleFolderPickerState)
		api.Post("/folder-picker", s.handlePickFolder)
		api.Post("/restore/folder", s.handleRestoreFolder)
		api.Post("/restore/folder/inspect", s.handleInspectBackupFolder)
		api.Post("/restore/encrypted", s.handleRestoreFolder)
		api.Post("/exports/selection", s.handleExportSelection)
		api.Post("/restore", s.handleRestore)

		api.Delete("/jobs/{id}", s.handleCancelJob)

		api.Get("/read-tracking", s.handleGetReadTracking)
		api.Put("/read-tracking", s.handlePutReadTracking)
		api.Get("/search-settings", s.handleGetSearchSettings)
		api.With(offlineGuard).Post("/search/japanese", s.handleInstallJapanese)
		api.Delete("/search/japanese/download", s.handleCancelJapanese)
		api.Delete("/search/japanese", s.handleRemoveJapanese)
		api.Get("/saved-searches", s.handleGetSavedSearches)
		api.Put("/saved-searches", s.handlePutSavedSearches)
		api.Get("/mcp", s.handleGetMCP)
		api.Put("/mcp", s.handlePutMCP)
		api.Post("/mcp/token", s.handleRotateMCPToken)
		api.Get("/session", s.handleSession)
		api.Put("/session/temporary-launches", s.handlePutTemporaryLaunches)
		api.Put("/session/database-mmap", s.handlePutDatabaseMmap)
		api.Put("/session/keep", s.handlePutKeepSession)
		api.Put("/session/offline", s.handlePutOffline)
		api.Post("/data/wipe", s.handleWipeData)

		api.Get("/update/check", s.handleUpdateCheck)
		api.With(offlineGuard).Post("/update/install", s.handleUpdateInstall)
		api.Get("/update/progress", s.handleUpdateProgress)
		api.Get("/update/notice", s.handleGetUpdateNotice)
		api.Put("/update/notice", s.handlePutUpdateNotice)
	})

	r.Handle("/*", spaHandler())

	return r
}
