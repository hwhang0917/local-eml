package importer

import (
	"bufio"
	"bytes"
	"context"
	"fmt"
	"io"
	"maps"
	"net/textproto"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/emersion/go-message"
	"github.com/emersion/go-message/mail"
	pst "github.com/mooijtech/go-pst/v6/pkg"
	"github.com/mooijtech/go-pst/v6/pkg/properties"
)

// pstSource reads an Outlook .pst archive. PST stores messages as MAPI
// property bags rather than RFC 822, so each item is rebuilt into an .eml:
// original transport headers when Outlook kept them, plus the plain/HTML
// body and attachments. Scan walks every folder collecting message ids so
// progress gets a real total; Open then loads one message at a time.
type pstSource struct {
	origin
	path string
	f    *os.File
	pf   *pst.File
}

func NewPstSource(path string) SourceCloser { return &pstSource{path: path} }

func (s *pstSource) Label() string { return "pst archive" }

func (s *pstSource) Scan(_ context.Context) ([]Item, error) {
	f, err := os.Open(s.path)
	if err != nil {
		return nil, fmt.Errorf("open pst: %w", err)
	}
	pf, err := pst.New(f)
	if err != nil {
		f.Close()
		return nil, fmt.Errorf("read pst: %w", err)
	}
	s.f, s.pf = f, pf

	type ref struct {
		id     pst.Identifier
		folder string
	}
	var refs []ref
	root, err := pf.GetRootFolder()
	if err == nil {
		err = walkPstFolders(&root, 0, "", func(folder *pst.Folder, path string) error {
			it, err := folder.GetMessageIterator()
			if err != nil {
				// go-pst reports an empty folder as an error; nothing to import there.
				return nil
			}
			for it.Next() {
				// ponytail: only mail items; contacts, appointments and tasks are
				// not emails and have no .eml shape to land in.
				if _, ok := it.Value().Properties.(*properties.Message); ok {
					refs = append(refs, ref{it.Value().Identifier, path})
				}
			}
			return it.Err()
		})
	}
	if err != nil {
		return nil, fmt.Errorf("scan pst: %w", err)
	}

	items := make([]Item, len(refs))
	for i, r := range refs {
		id := r.id
		items[i] = Item{
			Name:   archiveItemName(s.path, i+1),
			Folder: r.folder,
			Open: func(context.Context) (io.ReadCloser, error) {
				m, err := pf.GetMessage(id)
				if err != nil {
					return nil, fmt.Errorf("read pst message: %w", err)
				}
				var buf bytes.Buffer
				if err := writePstEML(&buf, m); err != nil {
					return nil, err
				}
				return io.NopCloser(&buf), nil
			},
		}
	}
	return items, nil
}

// walkPstFolders visits folder and everything under it with its path. The
// root (depth 0) and the "Top of Personal Folders" level under it (depth 1)
// are the file itself, as Outlook shows them, so their mail lands at the
// source's top and their children start the paths: "Inbox", "Inbox/Projects".
func walkPstFolders(folder *pst.Folder, depth int, path string, fn func(*pst.Folder, string) error) error {
	if err := fn(folder, path); err != nil {
		return err
	}
	if !folder.HasSubFolders {
		return nil
	}
	subs, err := folder.GetSubFolders()
	if err != nil {
		return fmt.Errorf("sub folders of %q: %w", folder.Name, err)
	}
	for i := range subs {
		p := path
		if depth >= 1 {
			p = strings.TrimPrefix(path+"/"+strings.ReplaceAll(subs[i].Name, "/", "∕"), "/")
		}
		if err := walkPstFolders(&subs[i], depth+1, p, fn); err != nil {
			return err
		}
	}
	return nil
}

func (s *pstSource) Close() error {
	if s.pf != nil {
		s.pf.Cleanup()
	}
	if s.f != nil {
		return s.f.Close()
	}
	return nil
}

// writePstEML rebuilds one PST message as RFC 822. Transport headers (when
// Outlook kept them) carry the real From/To/Date/Message-ID; MAPI properties
// fill whatever is missing, which is the normal case for Exchange-internal
// mail where the sender is just a display name.
func writePstEML(w io.Writer, m *pst.Message) error {
	p := m.Properties.(*properties.Message)

	var h mail.Header
	transport := parseTransportHeaders(p.GetTransportMessageHeaders())
	// Sorted so the rebuilt bytes are stable; map order would defeat dedup.
	for _, k := range slices.Sorted(maps.Keys(transport)) {
		if isBodyHeader(k) {
			continue
		}
		for _, v := range transport[k] {
			h.Add(k, v)
		}
	}
	if !h.Has("Subject") && p.GetSubject() != "" {
		h.SetSubject(p.GetSubject())
	}
	if !h.Has("From") {
		setNameAddr(&h, "From", p.GetSentRepresentingName(), p.GetSentRepresentingEmailAddress())
	}
	if !h.Has("To") && p.GetDisplayTo() != "" {
		h.SetText("To", p.GetDisplayTo())
	}
	if !h.Has("Cc") && p.GetDisplayCc() != "" {
		h.SetText("Cc", p.GetDisplayCc())
	}
	if !h.Has("Date") {
		if ns := p.GetClientSubmitTime(); ns != 0 {
			h.SetDate(time.Unix(0, ns))
		} else if ns := p.GetMessageDeliveryTime(); ns != 0 {
			h.SetDate(time.Unix(0, ns))
		}
	}
	if !h.Has("Message-Id") && p.GetInternetMessageId() != "" {
		h.Set("Message-Id", p.GetInternetMessageId())
	}
	if !h.Has("In-Reply-To") && p.GetInReplyToId() != "" {
		h.Set("In-Reply-To", p.GetInReplyToId())
	}
	if !h.Has("References") && p.GetInternetReferences() != "" {
		h.Set("References", p.GetInternetReferences())
	}

	// Boundaries are derived from the message id rather than random so the
	// same message rebuilds to the same bytes and the hash-based dedup holds
	// across re-imports of one archive.
	boundary := fmt.Sprintf("=_local-eml-pst-%d-", m.Identifier)
	h.SetContentType("multipart/mixed", map[string]string{"boundary": boundary + "mixed"})
	mw, err := message.CreateWriter(w, h.Header)
	if err != nil {
		return fmt.Errorf("write eml header: %w", err)
	}
	var alt message.Header
	alt.SetContentType("multipart/alternative", map[string]string{"boundary": boundary + "alt"})
	aw, err := mw.CreatePart(alt)
	if err != nil {
		return err
	}
	// ponytail: RTF-only bodies come out empty; add RTF de-encapsulation
	// (MS-OXRTFEX) if real archives turn out to lack PR_BODY/PR_HTML.
	text, html := p.GetBody(), pstHTMLBody(m, p)
	if text != "" || html == "" {
		if err := writePart(aw, "text/plain", text); err != nil {
			return err
		}
	}
	if html != "" {
		if err := writePart(aw, "text/html", html); err != nil {
			return err
		}
	}
	if err := aw.Close(); err != nil {
		return err
	}

	if has, _ := m.HasAttachments(); has {
		it, err := m.GetAttachmentIterator()
		if err != nil {
			return fmt.Errorf("read pst attachments: %w", err)
		}
		for it.Next() {
			if err := writeAttachment(mw, it.Value()); err != nil {
				return err
			}
		}
		if err := it.Err(); err != nil {
			return fmt.Errorf("read pst attachments: %w", err)
		}
	}
	return mw.Close()
}

// MAPI property ids for the HTML body and the message's internet code page.
const (
	pidTagHTML           = 0x1013
	pidTagInternetCodepg = 0x3FDE
)

// pstHTMLBody returns the HTML body. go-pst only maps PidTagHtml when it is
// stored as a Unicode string, but Outlook usually stores it as binary bytes
// in the message's internet code page, which go-pst then drops; those
// messages would import with an empty body. Read the bytes directly instead.
func pstHTMLBody(m *pst.Message, p *properties.Message) string {
	if html := p.GetBodyHtml(); html != "" {
		return html
	}
	prop, err := m.PropertyContext.GetPropertyByID(pidTagHTML)
	if err != nil || prop.Type != pst.PropertyTypeBinary {
		return ""
	}
	r, err := m.PropertyContext.GetPropertyReader(pidTagHTML, m.LocalDescriptors)
	if err != nil || r.Size() == 0 {
		return ""
	}
	raw := make([]byte, r.Size())
	if _, err := r.ReadAt(raw, 0); err != nil {
		return ""
	}
	return decodePstBytes(m, r, raw)
}

// decodePstBytes turns 8-bit text from a PST into UTF-8 using the message's
// internet code page, falling back to the bytes as they are when they are
// already UTF-8 or the code page is unknown.
func decodePstBytes(m *pst.Message, r pst.PropertyReader, raw []byte) string {
	cpid := 0
	if cr, err := m.PropertyContext.GetPropertyReader(pidTagInternetCodepg, m.LocalDescriptors); err == nil {
		if v, err := cr.GetInteger32(); err == nil {
			cpid = int(v)
		}
	}
	if cpid != 0 && cpid != 65001 {
		if s, err := r.DecodeString8(raw, cpid); err == nil {
			return s
		}
	}
	return strings.ToValidUTF8(string(raw), "\uFFFD")
}

func writePart(aw *message.Writer, contentType, body string) error {
	var ph message.Header
	ph.SetContentType(contentType, map[string]string{"charset": "utf-8"})
	ph.Set("Content-Transfer-Encoding", "quoted-printable")
	pw, err := aw.CreatePart(ph)
	if err != nil {
		return err
	}
	if _, err := io.WriteString(pw, body); err != nil {
		return err
	}
	return pw.Close()
}

func writeAttachment(mw *message.Writer, a *pst.Attachment) error {
	name := a.GetAttachLongFilename()
	if name == "" {
		name = a.GetAttachFilename()
	}
	if name == "" {
		name = "attachment"
	}
	ct := a.GetAttachMimeTag()
	if ct == "" {
		ct = "application/octet-stream"
	}
	var ah mail.AttachmentHeader
	ah.SetFilename(name)
	ah.SetContentType(ct, nil)
	ah.Set("Content-Transfer-Encoding", "base64")
	if cid := strings.Trim(a.GetAttachContentId(), "<>"); cid != "" {
		ah.Set("Content-Id", "<"+cid+">")
	}
	aw, err := mw.CreatePart(ah.Header)
	if err != nil {
		return err
	}
	if _, err := a.WriteTo(aw); err != nil {
		return fmt.Errorf("read pst attachment %q: %w", name, err)
	}
	return aw.Close()
}

// parseTransportHeaders is best-effort: a malformed line keeps whatever was
// parsed before it rather than dropping the whole block.
func parseTransportHeaders(raw string) textproto.MIMEHeader {
	if raw == "" {
		return nil
	}
	r := textproto.NewReader(bufio.NewReader(strings.NewReader(raw + "\r\n\r\n")))
	h, _ := r.ReadMIMEHeader()
	return h
}

// isBodyHeader drops the MIME framing of the original message: the body is
// regenerated, so those headers would describe parts that no longer exist.
func isBodyHeader(k string) bool {
	return strings.HasPrefix(k, "Content-") || k == "Mime-Version"
}

// setNameAddr writes a proper address when there is one; Exchange-internal
// mail only has a display name (address type EX), which goes in as text.
func setNameAddr(h *mail.Header, key, name, addr string) {
	switch {
	case strings.Contains(addr, "@"):
		h.SetAddressList(key, []*mail.Address{{Name: name, Address: addr}})
	case name != "":
		h.SetText(key, name)
	case addr != "":
		h.SetText(key, addr)
	}
}
