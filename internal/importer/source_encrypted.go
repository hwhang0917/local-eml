package importer

import (
	"context"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"filippo.io/age"

	"github.com/hwhang0917/local-eml/internal/backupcrypt"
)

// encryptedBackupSource reads the emails folder of an encrypted backup:
// "<sha>.eml.age" files, each decrypted as it is imported. Nothing decrypted
// touches the disk until the importer stores the message in the library.
type encryptedBackupSource struct {
	dir string
	id  age.Identity
}

// NewEncryptedBackupSource imports dir's .eml.age files with id.
func NewEncryptedBackupSource(dir string, id age.Identity) Source {
	return &encryptedBackupSource{dir: dir, id: id}
}

func (s *encryptedBackupSource) Label() string { return "encrypted backup" }

func (s *encryptedBackupSource) Scan(_ context.Context) ([]Item, error) {
	ents, err := os.ReadDir(s.dir)
	if err != nil {
		return nil, err
	}
	var items []Item
	for _, de := range ents {
		name := de.Name()
		if de.IsDir() || !strings.HasSuffix(name, ".eml"+backupcrypt.Suffix) {
			continue
		}
		p := filepath.Join(s.dir, name)
		items = append(items, Item{
			Name: strings.TrimSuffix(name, backupcrypt.Suffix),
			Open: func(context.Context) (io.ReadCloser, error) { return backupcrypt.Open(p, s.id) },
		})
	}
	sort.Slice(items, func(i, j int) bool { return items[i].Name < items[j].Name })
	return items, nil
}
