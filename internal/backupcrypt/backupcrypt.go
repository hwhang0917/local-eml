// Package backupcrypt encrypts backups with age (https://age-encryption.org).
//
// A backup folder that is encrypted gets its own X25519 key pair. Local Eml
// keeps only the public half (the recipient), so it can add to the backup
// without being able to read it: someone who takes the laptop, or the
// library's database, can't open the backup either. The private half (the
// identity) is written to the backup folder as key.age, itself encrypted
// with the user's passphrase, and shown to the user once as a recovery key.
//
// Every file is a standard age file. With the passphrase, or the recovery
// key, the age command-line tool opens the backup without Local Eml:
//
//	age -d -o key.txt key.age                 # asks for the passphrase
//	age -d -i key.txt -o mail.eml emails/<sha>.eml.age
package backupcrypt

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"filippo.io/age"
	"filippo.io/age/armor"
)

// Names inside an encrypted backup folder (and S3 prefix).
const (
	// Suffix marks an encrypted file: "<sha>.eml.age", "local-eml.db.age".
	Suffix = ".age"
	// KeyFile holds the backup's private key, encrypted with the passphrase.
	KeyFile = "key.age"
)

// MinPassphrase is the shortest passphrase accepted. The key file sits next
// to the backup, so the passphrase is all that guards it; scrypt slows each
// guess to about a second, and length does the rest.
const MinPassphrase = 12

var (
	// ErrWrongPassphrase is returned when key.age won't open with the
	// passphrase given.
	ErrWrongPassphrase = errors.New("wrong passphrase")
	// ErrShortPassphrase is returned for a passphrase under MinPassphrase.
	ErrShortPassphrase = fmt.Errorf("the passphrase must be at least %d characters", MinPassphrase)
	// ErrBadRecoveryKey is returned for text that isn't an age secret key.
	ErrBadRecoveryKey = errors.New("that is not a recovery key (it starts with AGE-SECRET-KEY-1)")
)

// Key is a new backup key: the recipient Local Eml keeps, the recovery key
// shown once, and key.age's contents.
type Key struct {
	Recipient   string
	RecoveryKey string
	Wrapped     []byte
}

// NewKey makes a key pair and wraps the private half with passphrase.
func NewKey(passphrase string) (Key, error) {
	if len([]rune(passphrase)) < MinPassphrase {
		return Key{}, ErrShortPassphrase
	}
	id, err := age.GenerateX25519Identity()
	if err != nil {
		return Key{}, err
	}
	wrapped, err := wrap(id, passphrase)
	if err != nil {
		return Key{}, err
	}
	return Key{Recipient: id.Recipient().String(), RecoveryKey: id.String(), Wrapped: wrapped}, nil
}

// wrap encrypts the identity with the passphrase, ASCII-armored so the file
// survives being opened in a text editor or pasted into an email.
func wrap(id *age.X25519Identity, passphrase string) ([]byte, error) {
	r, err := age.NewScryptRecipient(passphrase)
	if err != nil {
		return nil, err
	}
	var buf bytes.Buffer
	aw := armor.NewWriter(&buf)
	w, err := age.Encrypt(aw, r)
	if err != nil {
		return nil, err
	}
	fmt.Fprintf(w, "# Local Eml backup key. Keep it secret.\n# public key: %s\n%s\n", id.Recipient(), id)
	if err := w.Close(); err != nil {
		return nil, err
	}
	if err := aw.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// Unwrap opens key.age with the passphrase.
func Unwrap(wrapped []byte, passphrase string) (*age.X25519Identity, error) {
	sid, err := age.NewScryptIdentity(passphrase)
	if err != nil {
		return nil, err
	}
	r, err := age.Decrypt(armor.NewReader(bytes.NewReader(wrapped)), sid)
	if err != nil {
		var noMatch *age.NoIdentityMatchError
		if errors.As(err, &noMatch) {
			return nil, ErrWrongPassphrase
		}
		return nil, fmt.Errorf("read %s: %w", KeyFile, err)
	}
	plain, err := io.ReadAll(io.LimitReader(r, 4096))
	if err != nil {
		return nil, err
	}
	ids, err := age.ParseIdentities(bytes.NewReader(plain))
	if err != nil || len(ids) != 1 {
		return nil, fmt.Errorf("%s holds no key", KeyFile)
	}
	id, ok := ids[0].(*age.X25519Identity)
	if !ok {
		return nil, fmt.Errorf("%s holds an unexpected kind of key", KeyFile)
	}
	return id, nil
}

// ParseRecoveryKey reads a recovery key the user pasted.
func ParseRecoveryKey(s string) (*age.X25519Identity, error) {
	id, err := age.ParseX25519Identity(strings.TrimSpace(s))
	if err != nil {
		return nil, ErrBadRecoveryKey
	}
	return id, nil
}

// ParseRecipient reads a stored recipient.
func ParseRecipient(s string) (*age.X25519Recipient, error) {
	return age.ParseX25519Recipient(s)
}

// EncryptFile writes src to dst encrypted for recipient, through a temp file
// in dst's folder, so a crash never leaves a half-written file that a later
// run would take for a finished one.
func EncryptFile(src, dst string, recipient age.Recipient) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	tmp, err := os.CreateTemp(filepath.Dir(dst), ".tmp-*")
	if err != nil {
		return err
	}
	ok := false
	defer func() {
		if !ok {
			tmp.Close()
			os.Remove(tmp.Name())
		}
	}()
	w, err := age.Encrypt(tmp, recipient)
	if err != nil {
		return err
	}
	if _, err := io.Copy(w, in); err != nil {
		return err
	}
	if err := w.Close(); err != nil {
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmp.Name(), dst); err != nil {
		return err
	}
	ok = true
	return nil
}

// Reader returns src encrypted for recipient, for streaming uploads.
func Reader(src io.Reader, recipient age.Recipient) (io.Reader, error) {
	return age.EncryptReader(src, recipient)
}

// Open returns the plaintext of an encrypted file.
func Open(path string, id age.Identity) (io.ReadCloser, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	r, err := age.Decrypt(f, id)
	if err != nil {
		f.Close()
		return nil, fmt.Errorf("%s: %w", filepath.Base(path), err)
	}
	return struct {
		io.Reader
		io.Closer
	}{r, f}, nil
}

// Matches reports whether id is the private half of recipient.
func Matches(id *age.X25519Identity, recipient string) bool {
	return id.Recipient().String() == recipient
}
