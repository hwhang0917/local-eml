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

// link files the message with this hash, new or a duplicate alike: a
// duplicate is how mail imported before folders existed gets filed, by
// importing its account or file again. A failure is logged, never fatal: the
// message is in the library either way, only Unsorted.
func (l *folderLinker) link(ctx context.Context, folder, sha string) {
	if l == nil {
		return
	}
	if err := l.tryLink(ctx, folder, sha); err != nil {
		l.log.Warn("file in folder failed",
			slog.String("folder", folder), slog.String("sha256", sha), slog.String("err", err.Error()))
	}
}

func (l *folderLinker) tryLink(ctx context.Context, folder, sha string) error {
	if l.srcID == 0 {
		id, err := l.store.EnsureMailSource(ctx, l.origin.Kind, l.origin.Key, l.origin.Name)
		if err != nil {
			return err
		}
		l.srcID = id
	}
	folder = store.CleanFolderPath(folder)
	fid, ok := l.folders[folder]
	if !ok {
		id, err := l.store.EnsureFolder(ctx, l.srcID, folder)
		if err != nil {
			return err
		}
		fid = id
		l.folders[folder] = fid
	}
	return l.store.LinkEmailFolder(ctx, sha, fid)
}
