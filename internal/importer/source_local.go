package importer

import (
	"archive/zip"
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/emersion/go-mbox"

	"github.com/hwhang0917/local-eml/internal/ziplist"
)

// localFilesSource reads files already on disk (multipart temp files).
// filterEML drops non-.eml names.
type localFilesSource struct {
	origin
	label     string
	paths     []string
	names     []string
	filterEML bool
	// dirs, when set, is each file's folder inside a picked folder.
	dirs []string
}

// NewLocalSource imports every listed file: a single upload is taken at its
// word whatever its name.
func NewLocalSource(label string, paths, names []string) Source {
	return &localFilesSource{label: label, paths: paths, names: names}
}

// NewLocalEMLSource imports only the .eml files among the listed ones, which
// is what a folder drop wants.
func NewLocalEMLSource(label string, paths, names []string) Source {
	return &localFilesSource{label: label, paths: paths, names: names, filterEML: true}
}

// NewLocalFolderSource imports the .eml files of a picked folder; dirs[i] is
// where file i sat in it ("" for the top), which becomes its folder.
func NewLocalFolderSource(label string, paths, names, dirs []string) Source {
	return &localFilesSource{label: label, paths: paths, names: names, filterEML: true, dirs: dirs}
}

func (s *localFilesSource) Label() string { return s.label }

func (s *localFilesSource) Scan(_ context.Context) ([]Item, error) {
	items := make([]Item, 0, len(s.names))
	for i, name := range s.names {
		if s.filterEML && !IsEML(name) {
			continue
		}
		p := s.paths[i]
		it := Item{
			Name: name,
			Open: func(context.Context) (io.ReadCloser, error) { return os.Open(p) },
		}
		if i < len(s.dirs) {
			it.Folder = s.dirs[i]
		}
		items = append(items, it)
	}
	return items, nil
}

// zipSource streams the messages out of a zip archive: every .eml entry,
// and every message of every .mbox entry (a Google Takeout export is a zip
// holding Takeout/<Mail>/<label>.mbox). The archive is opened in Scan and
// held until Close (called by the driver via io.Closer).
type zipSource struct {
	origin
	path string
	zr   *zip.ReadCloser

	// The mbox entry being read, if any. Its messages are handed out by one
	// shared reader, so they must be opened in item order, as the job driver
	// does (see mboxSource).
	mboxEntry *zip.File
	mboxRC    io.ReadCloser
	mboxR     *mbox.Reader
}

func NewZipSource(path string) SourceCloser { return &zipSource{path: path} }

func (s *zipSource) Label() string { return "zip archive" }

func (s *zipSource) Scan(_ context.Context) ([]Item, error) {
	zr, err := zip.OpenReader(s.path)
	if err != nil {
		return nil, fmt.Errorf("open zip: %w", err)
	}
	s.zr = zr
	names := ziplist.Names(zr.File)
	var items []Item
	for i, f := range zr.File {
		if f.FileInfo().IsDir() {
			continue
		}
		switch name := names[i]; {
		case IsEML(name):
			items = append(items, zipItem(f, name))
		case IsMbox(name):
			mi, err := s.mboxItems(f, name)
			if err != nil {
				return nil, fmt.Errorf("%s: %w", name, err)
			}
			items = append(items, mi...)
		}
	}
	return items, nil
}

// zipItem wraps one archive entry. The header's size is checked before
// inflating: a tiny entry can expand to many gigabytes, and the spool would
// see all of it before the cap.
func zipItem(ze *zip.File, name string) Item {
	open := func(context.Context) (io.ReadCloser, error) { return ze.Open() }
	if ze.UncompressedSize64 > MaxMessageBytes {
		open = func(context.Context) (io.ReadCloser, error) { return nil, ErrMessageTooLarge }
	}
	// Folders inside the archive become folders of the source.
	dir, base := zipDir(name)
	return Item{Name: base, Open: open, Folder: dir}
}

// mboxItems counts the messages of an .mbox entry in a first pass, then
// returns one item per message. The mbox becomes a folder named after it
// (Takeout/Mail/Starred.mbox files under Takeout/Mail/Starred), the way a
// Gmail label is a folder.
func (s *zipSource) mboxItems(ze *zip.File, name string) ([]Item, error) {
	rc, err := ze.Open()
	if err != nil {
		return nil, fmt.Errorf("open mbox: %w", err)
	}
	n, err := countMbox(rc)
	rc.Close()
	if err != nil {
		return nil, err
	}
	dir, base := zipDir(name)
	folder := strings.TrimSuffix(base, filepath.Ext(base))
	if dir != "" {
		folder = dir + "/" + folder
	}
	items := make([]Item, n)
	for i := range items {
		items[i] = Item{
			Name:   archiveItemName(base, i+1),
			Folder: folder,
			Open: func(context.Context) (io.ReadCloser, error) {
				if err := s.useMbox(ze); err != nil {
					return nil, err
				}
				m, err := s.mboxR.NextMessage()
				if err != nil {
					return nil, fmt.Errorf("read mbox message: %w", err)
				}
				return io.NopCloser(m), nil
			},
		}
	}
	return items, nil
}

// useMbox points the shared mbox reader at ze, opening it on first use.
func (s *zipSource) useMbox(ze *zip.File) error {
	if s.mboxEntry == ze {
		return nil
	}
	s.closeMbox()
	rc, err := ze.Open()
	if err != nil {
		return fmt.Errorf("open mbox: %w", err)
	}
	s.mboxEntry, s.mboxRC, s.mboxR = ze, rc, mbox.NewReader(rc)
	return nil
}

func (s *zipSource) closeMbox() {
	if s.mboxRC != nil {
		s.mboxRC.Close()
	}
	s.mboxEntry, s.mboxRC, s.mboxR = nil, nil, nil
}

// zipDir splits an entry name into its folder ("" at the top) and base name.
func zipDir(name string) (string, string) {
	dir := filepath.ToSlash(filepath.Dir(filepath.FromSlash(name)))
	if dir == "." {
		dir = ""
	}
	return dir, filepath.Base(filepath.FromSlash(name))
}

func (s *zipSource) Close() error {
	s.closeMbox()
	if s.zr != nil {
		return s.zr.Close()
	}
	return nil
}
