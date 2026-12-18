package server

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"mime/multipart"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/hwhang0917/local-eml/internal/importer"
	"github.com/hwhang0917/local-eml/internal/mailauth"
	"github.com/hwhang0917/local-eml/internal/store"
)

func (s *Server) handleImportUpload(w http.ResponseWriter, r *http.Request) {
	files, ok := uploadedFiles(w, r)
	if !ok {
		return
	}
	paths, names, err := saveUploads(files)
	if err != nil {
		removeAll(paths)
		http.Error(w, "save uploads: "+err.Error(), http.StatusInternalServerError)
		return
	}

	kind := detectKind(files)
	sourceName := files[0].Filename
	if len(files) > 1 {
		sourceName = fmt.Sprintf("(%d files)", len(files))
	}
	id, err := s.queueJob(r.Context(), kind, sourceName)
	if err != nil {
		removeAll(paths)
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	src := uploadSource(kind, sourceName, paths, names, uploadDirs(r, len(files)))
	slog.Info("import requested",
		slog.String("import_id", id),
		slog.String("kind", kind),
		slog.String("source", sourceName),
		slog.Int("files", len(files)),
	)
	go s.runJob(id, kind, src, func() { removeAll(paths) }, nil)
	writeJobAccepted(w, "import_id", id, kind, nil)
}

// handleResync re-imports every .eml already in the blob directory. Rows the
// database knows are skipped as duplicates by their hash; files without a row
// get parsed and indexed. Running it as a normal import job means progress,
// cancellation and the job list all come for free.
func (s *Server) handleResync(w http.ResponseWriter, r *http.Request) {
	dir := s.Importer.Paths.EML
	entries, err := os.ReadDir(dir)
	if err != nil {
		http.Error(w, "read blob dir: "+err.Error(), http.StatusInternalServerError)
		return
	}
	var paths, names []string
	for _, e := range entries {
		if e.IsDir() || !importer.IsEML(e.Name()) {
			continue
		}
		paths = append(paths, filepath.Join(dir, e.Name()))
		names = append(names, e.Name())
	}

	id, err := s.queueJob(r.Context(), kindResync, dir)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	src := importer.NewLocalEMLSource("library resync", paths, names)

	slog.Info("resync requested",
		slog.String("import_id", id),
		slog.Int("files", len(paths)),
	)
	// No cleanup: unlike uploads, these paths are the blobs themselves.
	go s.runJob(id, kindResync, src, nil, nil)
	writeJobAccepted(w, "import_id", id, kindResync, map[string]any{"total": len(paths)})
}

// maxFinishedImports caps one page of handleListFinishedImports. The SPA
// polls every half minute, so even a burst of syncs fits easily.
const maxFinishedImports = 50

// handleListFinishedImports lists jobs of one kind that finished at or after
// ?since= (Unix seconds). The SPA asks for kind=imap-sync to notice that a
// background sync brought in new mail.
func (s *Server) handleListFinishedImports(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	kind := q.Get("kind")
	if kind == "" {
		http.Error(w, "kind is required", http.StatusBadRequest)
		return
	}
	since, err := strconv.ParseInt(q.Get("since"), 10, 64)
	if err != nil || since < 0 {
		http.Error(w, "invalid since", http.StatusBadRequest)
		return
	}
	imports, err := s.Store.ListFinishedImports(r.Context(), kind, since, maxFinishedImports)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	writeJSON(w, http.StatusOK, imports)
}

func (s *Server) handleImportStatus(w http.ResponseWriter, r *http.Request) {
	imp, err := s.Store.GetImport(r.Context(), chi.URLParam(r, "id"))
	if err != nil {
		http.Error(w, "not found", http.StatusNotFound)
		return
	}
	writeJSON(w, http.StatusOK, imp)
}

func (s *Server) handleImportEvents(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	flusher, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "streaming unsupported", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	w.Header().Set("X-Accel-Buffering", "no")
	flusher.Flush()

	ch, cancel := s.Hub.Subscribe(id)
	defer cancel()

	// A job that already ended has no stream left; replay its outcome once.
	if imp, err := s.Store.GetImport(r.Context(), id); err == nil &&
		(imp.Status == store.ImportDone || imp.Status == store.ImportError) {
		ev := importer.Event{
			Type: importer.EventDone, Phase: "Completed",
			Processed: imp.Processed, Total: imp.Total,
		}
		if imp.Status == store.ImportError {
			ev.Type = importer.EventError
			ev.Phase = "Failed"
		}
		writeSSE(w, flusher, ev)
		return
	}

	for {
		select {
		case <-r.Context().Done():
			return
		case ev, ok := <-ch:
			if !ok {
				return
			}
			writeSSE(w, flusher, ev)
		}
	}
}

func writeSSE(w http.ResponseWriter, flusher http.Flusher, ev importer.Event) {
	data, err := json.Marshal(ev)
	if err != nil {
		return
	}
	_, _ = fmt.Fprintf(w, "data: %s\n\n", data)
	flusher.Flush()
}

// detectKind picks the source from the upload: one archive is opened as such,
// one other file is imported as-is, several files are treated as a folder.
func detectKind(files []*multipart.FileHeader) string {
	if len(files) != 1 {
		return kindDir
	}
	switch strings.ToLower(filepath.Ext(files[0].Filename)) {
	case ".zip":
		return kindZip
	case ".mbox":
		return kindMbox
	case ".pst":
		return kindPst
	}
	return kindFile
}

// uploadSource opens the saved uploads as the importer source for kind, with
// the origin the folder view files them under. An archive kind always holds
// exactly one file, named by the upload; loose files go to Uploads, and a
// picked folder becomes a source of its own named after its top folder.
func uploadSource(kind, sourceName string, paths, names []string, dirs []string) importer.Source {
	switch kind {
	case kindZip:
		return importer.WithOrigin(importer.NewZipSource(paths[0]), importer.FileOrigin(store.SourceZip, names[0]))
	case kindMbox:
		return importer.WithOrigin(importer.NewMboxSource(paths[0]), importer.FileOrigin(store.SourceMbox, names[0]))
	case kindPst:
		return importer.WithOrigin(importer.NewPstSource(paths[0]), importer.FileOrigin(store.SourcePST, names[0]))
	case kindFile:
		return importer.WithOrigin(importer.NewLocalSource(sourceName, paths, names), importer.UploadsOrigin())
	default: // kindDir
		if top, sub, ok := splitPickedFolder(dirs); ok {
			return importer.WithOrigin(importer.NewLocalFolderSource(sourceName, paths, names, sub),
				importer.FileOrigin(store.SourceFolder, top))
		}
		return importer.WithOrigin(importer.NewLocalEMLSource(sourceName, paths, names), importer.UploadsOrigin())
	}
}

// uploadDirField carries each file's folder inside a picked folder, in the
// same order as the files: the browser's webkitRelativePath without the file
// name. Go's multipart reader keeps only a file's base name, so the path
// can't ride on the file part itself.
const uploadDirField = "dir"

// uploadDirs returns the dir values when there is one per file, else nil.
func uploadDirs(r *http.Request, n int) []string {
	if r.MultipartForm == nil {
		return nil
	}
	dirs := r.MultipartForm.Value[uploadDirField]
	if len(dirs) != n {
		return nil
	}
	return dirs
}

// splitPickedFolder splits the dirs of a picked folder into the folder's own
// name and each file's path below it. It reports false unless every file
// shares one top folder, as a folder picked in the browser always does.
func splitPickedFolder(dirs []string) (string, []string, bool) {
	if len(dirs) == 0 {
		return "", nil, false
	}
	top := ""
	sub := make([]string, len(dirs))
	for i, d := range dirs {
		d = store.CleanFolderPath(d)
		head, rest, _ := strings.Cut(d, "/")
		if head == "" || (top != "" && head != top) {
			return "", nil, false
		}
		top, sub[i] = head, rest
	}
	return top, sub, true
}

func saveUploads(files []*multipart.FileHeader) ([]string, []string, error) {
	paths := make([]string, 0, len(files))
	names := make([]string, 0, len(files))
	for _, h := range files {
		path, err := saveOne(h)
		if err != nil {
			return paths, names, err
		}
		paths = append(paths, path)
		names = append(names, h.Filename)
	}
	return paths, names, nil
}

func saveOne(h *multipart.FileHeader) (string, error) {
	src, err := h.Open()
	if err != nil {
		return "", err
	}
	defer src.Close()
	return copyToTemp(src, "upload-*")
}

func removeAll(paths []string) {
	for _, p := range paths {
		_ = os.Remove(p)
	}
}

// s3Body is the JSON both S3 endpoints take.
type s3Body struct {
	AccessKeyID     string `json:"accessKeyId"`
	SecretAccessKey string `json:"secretAccessKey"`
	SessionToken    string `json:"sessionToken"`
	Region          string `json:"region"`
	Bucket          string `json:"bucket"`
	Prefix          string `json:"prefix"`
	Endpoint        string `json:"endpoint"`
	PathStyle       bool   `json:"pathStyle"`
}

// decodeS3Config reads and validates an S3 request. On failure the response
// is already written.
func decodeS3Config(w http.ResponseWriter, r *http.Request) (importer.S3Config, bool) {
	var body s3Body
	if !decodeJSON(w, r, &body) {
		return importer.S3Config{}, false
	}
	cfg := importer.S3Config{
		AccessKeyID:     body.AccessKeyID,
		SecretAccessKey: body.SecretAccessKey,
		SessionToken:    body.SessionToken,
		Region:          strings.TrimSpace(body.Region),
		Bucket:          strings.TrimSpace(body.Bucket),
		Prefix:          strings.TrimSpace(body.Prefix),
		PathStyle:       body.PathStyle,
	}
	if cfg.Bucket == "" {
		http.Error(w, "bucket is required", http.StatusBadRequest)
		return importer.S3Config{}, false
	}
	endpoint, err := importer.NormalizeEndpoint(body.Endpoint)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return importer.S3Config{}, false
	}
	cfg.Endpoint = endpoint
	if err := importer.CheckRegion(cfg.Region, cfg.Endpoint); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return importer.S3Config{}, false
	}
	return cfg, true
}

// s3Logger tags log lines with the destination, never the secret.
func s3Logger(cfg importer.S3Config) *slog.Logger {
	return slog.With(
		slog.String("bucket", cfg.Bucket),
		slog.String("prefix", cfg.Prefix),
		slog.String("region", cfg.Region),
		slog.String("endpoint", cfg.Endpoint),
		slog.Bool("path_style", cfg.PathStyle),
		slog.Bool("static_creds", cfg.AccessKeyID != ""),
	)
}

func (s *Server) handleImportS3(w http.ResponseWriter, r *http.Request) {
	cfg, ok := decodeS3Config(w, r)
	if !ok {
		return
	}
	src := importer.NewS3Source(cfg)
	id, err := s.queueJob(r.Context(), kindS3, src.Label())
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	s3Logger(cfg).Info("import requested", slog.String("import_id", id), slog.String("kind", kindS3))
	go s.runJob(id, kindS3, src, nil, nil)
	writeJobAccepted(w, "import_id", id, kindS3, nil)
}

func (s *Server) handleImportImap(w http.ResponseWriter, r *http.Request) {
	var body struct {
		ProfileID int64  `json:"profile_id,omitempty"`
		Host      string `json:"host"`
		Port      int    `json:"port"`
		Username  string `json:"username"`
		Password  string `json:"password"`
		imapAuthBody
		Folders []string `json:"folders,omitempty"`
		// Folder is the single-folder field of older clients.
		Folder string `json:"folder,omitempty"`
	}
	if !decodeJSON(w, r, &body) {
		return
	}
	cfg, profile, err := s.resolveIMAPConfig(r.Context(), body.ProfileID, importer.IMAPConfig{
		Host:     strings.TrimSpace(body.Host),
		Port:     body.Port,
		Username: strings.TrimSpace(body.Username),
		Password: body.Password,
		Folders:  cleanFolders(body.Folders, body.Folder),
	}, body.imapAuthBody)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	src := importer.NewIMAPSource(cfg)
	id, err := s.queueJob(r.Context(), kindIMAP, src.Label())
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	syncing := profile != nil && profile.SyncEnabled
	switch {
	case cfg.OAuthToken != nil && profile != nil:
		// A sign-in is kept for a saved account of the same provider and
		// address only, with or without sync, so the account imports again
		// without signing in.
		if prov := oauthProvider(profile); prov != nil && body.login() != "" && sameIMAPServer(cfg, profile) {
			if l, err := s.finishedLogin(prov, body.login()); err == nil {
				s.rememberOAuthToken(r.Context(), profile.ID, l)
			}
		}
	case !syncing:
	case oauthProvider(profile) == nil && body.Password != "":
		s.rememberIMAPPassword(r.Context(), profile.ID, body.Password)
	}

	slog.Info("import requested",
		slog.String("import_id", id),
		slog.String("kind", kindIMAP),
		slog.String("host", cfg.Host),
		slog.Int("port", cfg.Port),
		slog.String("username", cfg.Username),
		slog.Bool("oauth", cfg.OAuthToken != nil),
		slog.Any("folders", cfg.Mailboxes()),
		slog.Bool("incremental", cfg.Incremental),
	)

	// Any import of a profile's own server refreshes its folder list; only
	// a syncing profile keeps the cursors.
	var afterDone func()
	if profile != nil && sameIMAPServer(cfg, profile) {
		profileID := profile.ID
		afterDone = func() { s.persistIMAPSyncState(profileID, src, syncing) }
	}
	go s.runJob(id, kindIMAP, src, nil, afterDone)
	writeJobAccepted(w, "import_id", id, kindIMAP, nil)
}

// rememberIMAPPassword stores a freshly supplied password on a sync-enabled
// profile so the background poller can log in later.
func (s *Server) rememberIMAPPassword(ctx context.Context, profileID int64, password string) {
	if s.Secret == nil {
		return
	}
	blob, err := s.Secret.Encrypt([]byte(password))
	if err == nil {
		err = s.Store.SetIMAPProfilePassword(ctx, profileID, blob)
	}
	if err != nil {
		slog.Warn("store imap password failed",
			slog.Int64("profile_id", profileID), slog.String("err", err.Error()))
		return
	}
	s.kickIdle() // the profile can be watched now
}

// resolveIMAPConfig fills in what the request left blank from the saved
// profile, falls back to its stored password when sync is enabled, and turns
// on incremental fetching once a cursor exists. It returns a validation error
// if the final config doesn't have everything needed to log in.
func (s *Server) resolveIMAPConfig(ctx context.Context, profileID int64, cfg importer.IMAPConfig, auth imapAuthBody) (importer.IMAPConfig, *store.IMAPProfile, error) {
	var profile *store.IMAPProfile
	if profileID > 0 {
		p, err := s.Store.GetIMAPProfile(ctx, profileID)
		if err != nil {
			return cfg, nil, fmt.Errorf("load profile: %w", err)
		}
		profile = p
	}
	method := auth.Auth
	if method == "" && profile != nil {
		method = profile.Auth
	}
	if method != "" && method != store.AuthPassword {
		prov := mailauth.ByID(method)
		if prov == nil {
			return cfg, profile, fmt.Errorf("invalid auth")
		}
		return s.resolveOAuthConfig(ctx, prov, profile, cfg, auth.login())
	}
	if profile != nil {
		p := profile
		cfg = profileDefaults(cfg, p)
		// The stored password only ever goes to the server it was saved for.
		// A request that names another host, port or user must bring its own,
		// or anyone who can reach the API could point the profile at a server
		// they control and collect the secret.
		if cfg.Password == "" && oauthProvider(p) == nil && p.SyncEnabled && p.HasPassword && sameIMAPServer(cfg, p) {
			cfg.Password = s.storedIMAPPassword(ctx, p.ID)
		}
		// A first sync fetches everything once; the cursor only exists after.
		if p.SyncEnabled {
			cfg = withSyncCursor(cfg, p)
		}
	}
	if cfg.Host == "" || cfg.Username == "" || cfg.Password == "" {
		return cfg, profile, fmt.Errorf("host, username and password are required")
	}
	return cfg, profile, nil
}

// imapAuthBody is how a request signs in when it isn't with a password:
// Auth "microsoft" or "google" and the id of a finished sign-in with that
// provider. ms_login is the field's name from before Google sign-in.
type imapAuthBody struct {
	Auth       string `json:"auth,omitempty"`
	OAuthLogin string `json:"oauth_login,omitempty"`
	MSLogin    string `json:"ms_login,omitempty"`
}

// login is the sign-in id the request named.
func (b imapAuthBody) login() string {
	if b.OAuthLogin != "" {
		return b.OAuthLogin
	}
	return b.MSLogin
}

// resolveOAuthConfig builds the settings for a Microsoft or Google mailbox.
// The server is always the provider's: an access token is never sent
// anywhere else. The token comes from the sign-in the request names, else
// from the profile's stored sign-in under the same rule as a stored
// password.
func (s *Server) resolveOAuthConfig(ctx context.Context, prov *mailauth.Provider, p *store.IMAPProfile, cfg importer.IMAPConfig, loginID string) (importer.IMAPConfig, *store.IMAPProfile, error) {
	if !prov.Enabled() {
		return cfg, p, errProviderOff(prov)
	}
	if p != nil {
		cfg = profileDefaults(cfg, p)
	}
	cfg.Host, cfg.Port, cfg.Password = prov.IMAPHost, prov.IMAPPort, ""
	cfg.Gmail = prov == mailauth.Google
	if loginID != "" {
		l, err := s.finishedLogin(prov, loginID)
		if err != nil {
			return cfg, p, err
		}
		if cfg.Username == "" {
			cfg.Username = l.view().Email
		}
		cfg.OAuthToken = l.accessToken
	} else if oauthProvider(p) == prov && p.HasPassword && sameIMAPServer(cfg, p) {
		id := p.ID
		cfg.OAuthToken = func(ctx context.Context) (string, error) { return s.profileAccessToken(ctx, prov, id) }
	}
	if cfg.OAuthToken == nil {
		return cfg, p, errNeedsSignIn{prov}
	}
	if cfg.Username == "" {
		return cfg, p, fmt.Errorf("username is required")
	}
	if p != nil && p.SyncEnabled {
		cfg = withSyncCursor(cfg, p)
	}
	return cfg, p, nil
}

// sameIMAPServer reports whether cfg logs in to the profile's own server.
func sameIMAPServer(cfg importer.IMAPConfig, p *store.IMAPProfile) bool {
	port := 0
	if p.Port != nil {
		port = *p.Port
	}
	return cfg.Host == p.Host && cfg.Port == port && cfg.Username == p.Username
}

// storedIMAPPassword decrypts the profile's saved password. It returns ""
// when there is none or it cannot be read, which the caller then reports as
// a missing password.
func (s *Server) storedIMAPPassword(ctx context.Context, profileID int64) string {
	if s.Secret == nil {
		return ""
	}
	blob, err := s.Store.GetIMAPProfilePassword(ctx, profileID)
	if err != nil || len(blob) == 0 {
		return ""
	}
	plain, err := s.Secret.Decrypt(blob)
	if err != nil {
		return ""
	}
	return string(plain)
}

// persistIMAPSyncState records the server's folder list on the profile and,
// when cursors is set, where each folder's sync stopped so the next one picks
// up from there.
func (s *Server) persistIMAPSyncState(profileID int64, src importer.Source, cursors bool) {
	reporter, ok := src.(importer.SyncReporter)
	if !ok {
		return
	}
	res, ok := reporter.SyncResult()
	if !ok {
		return
	}
	ctx := context.Background()
	now := time.Now().Unix()
	if err := s.Store.SetIMAPKnownFolders(ctx, profileID, res.Folders, now); err != nil {
		slog.Warn("save imap folder list failed",
			slog.Int64("profile_id", profileID), slog.String("err", err.Error()))
	}
	if !cursors {
		return
	}
	if err := s.Store.UpdateIMAPProfileSyncState(ctx, profileID, res.Cursors, now); err != nil {
		slog.Warn("persist imap sync state failed",
			slog.Int64("profile_id", profileID), slog.String("err", err.Error()))
	}
}
