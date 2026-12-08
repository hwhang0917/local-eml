package importer

import (
	"archive/zip"
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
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

// zipSource streams .eml entries out of a zip archive. The archive is opened
// in Scan and held until Close (called by the driver via io.Closer).
type zipSource struct {
	origin
	path string
	zr   *zip.ReadCloser
}

func NewZipSource(path string) SourceCloser { return &zipSource{path: path} }

func (s *zipSource) Label() string { return "zip archive" }

func (s *zipSource) Scan(_ context.Context) ([]Item, error) {
	zr, err := zip.OpenReader(s.path)
	if err != nil {
		return nil, fmt.Errorf("open zip: %w", err)
	}
	s.zr = zr
	var items []Item
	for _, f := range zr.File {
		if f.FileInfo().IsDir() || !IsEML(f.Name) {
			continue
		}
		items = append(items, zipItem(f))
	}
	return items, nil
}

// zipItem wraps one archive entry. The header's size is checked before
// inflating: a tiny entry can expand to many gigabytes, and the spool would
// see all of it before the cap.
func zipItem(ze *zip.File) Item {
	open := func(context.Context) (io.ReadCloser, error) { return ze.Open() }
	if ze.UncompressedSize64 > MaxMessageBytes {
		open = func(context.Context) (io.ReadCloser, error) { return nil, ErrMessageTooLarge }
	}
	// Folders inside the archive become folders of the source.
	dir := filepath.ToSlash(filepath.Dir(filepath.FromSlash(ze.Name)))
	if dir == "." {
		dir = ""
	}
	return Item{Name: filepath.Base(ze.Name), Open: open, Folder: dir}
}

func (s *zipSource) Close() error {
	if s.zr != nil {
		return s.zr.Close()
	}
	return nil
}
