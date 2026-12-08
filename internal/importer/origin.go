package importer

import (
	"context"
	"log/slog"
	"path"
	"strings"

	"github.com/hwhang0917/local-eml/internal/store"
)

// Origin names where a source's mail comes from, for the folder view: an
// account (IMAP login, S3 bucket) or an imported file. Kind and Key are the
// identity, so importing the same account or file again files mail in the
// same place; Name is what the sidebar shows. See store/folders.go.
type Origin struct {
	Kind string
	Key  string
	Name string
}

// Originer is a Source that knows its origin. A source without one (a
// library resync, a lost blob put back) files nothing: its mail is Unsorted
// unless something else already filed it.
type Originer interface {
	Origin() (Origin, bool)
}

// origin is embedded by sources whose origin the caller sets: a file source
// only sees a temporary path, while the server knows the upload's real name.
type origin struct{ o *Origin }

func (x *origin) Origin() (Origin, bool) {
	if x.o == nil {
		return Origin{}, false
	}
	return *x.o, true
}

func (x *origin) setOrigin(o Origin) { x.o = &o }

// WithOrigin sets the origin of a file source and returns it. Sources that
// work out their own (IMAP, S3) or take none are returned unchanged.
func WithOrigin(src Source, o Origin) Source {
	if s, ok := src.(interface{ setOrigin(Origin) }); ok && o.Kind != "" && o.Key != "" {
		s.setOrigin(o)
	}
	return src
}

// FileOrigin is the origin of an imported file, keyed by its name: the same
// PST imported twice fills the same folders.
func FileOrigin(kind, fileName string) Origin {
	name := path.Base(strings.ReplaceAll(fileName, "\\", "/"))
	return Origin{Kind: kind, Key: strings.ToLower(name), Name: name}
}

// UploadsOrigin collects loose .eml files dropped onto the Import page.
func UploadsOrigin() Origin {
	return Origin{Kind: store.SourceUpload, Key: "uploads"}
}

// folderLinker files each imported message in its item's folder. The source
// row is made on the first message, so a scan that finds nothing leaves no
// empty entry in the sidebar.
type folderLinker struct {
	store   *store.Store
	origin  Origin
	srcID   int64
	folders map[string]int64
	log     *slog.Logger
}

func newFolderLinker(src Source, st *store.Store, log *slog.Logger) *folderLinker {
	o, ok := Origin{}, false
	if or, is := src.(Originer); is {
		o, ok = or.Origin()
	}
	if !ok || st == nil {
		return nil
	}
	return &folderLinker{store: st, origin: o, folders: map[string]int64{}, log: log}
}

// folderID returns the id of folder in this source, creating the source and
// folder rows on first use. 0 means "don't file": no linker, or a failure,
// which is logged and never fatal (the message is imported, only Unsorted).
func (l *folderLinker) folderID(ctx context.Context, folder string) int64 {
	if l == nil {
		return 0
	}
	id, err := l.tryFolderID(ctx, folder)
	if err != nil {
		l.log.Warn("folder lookup failed", slog.String("folder", folder), slog.String("err", err.Error()))
		return 0
	}
	return id
}

func (l *folderLinker) tryFolderID(ctx context.Context, folder string) (int64, error) {
	if l.srcID == 0 {
		id, err := l.store.EnsureMailSource(ctx, l.origin.Kind, l.origin.Key, l.origin.Name)
		if err != nil {
			return 0, err
		}
		l.srcID = id
	}
	folder = store.CleanFolderPath(folder)
	if fid, ok := l.folders[folder]; ok {
		return fid, nil
	}
	fid, err := l.store.EnsureFolder(ctx, l.srcID, folder)
	if err != nil {
		return 0, err
	}
	l.folders[folder] = fid
	return fid, nil
}

// linkDuplicate files a message that was already in the library. A new
// message is filed inside its own insert (EmailRow.FolderID); a duplicate is
// how mail imported before folders existed gets filed, by importing its
// account or file again.
func (l *folderLinker) linkDuplicate(ctx context.Context, folderID int64, sha string) {
	if l == nil || folderID == 0 {
		return
	}
	if err := l.store.LinkEmailFolder(ctx, sha, folderID); err != nil {
		l.log.Warn("file in folder failed", slog.Int64("folder_id", folderID),
			slog.String("sha256", sha), slog.String("err", err.Error()))
	}
}
