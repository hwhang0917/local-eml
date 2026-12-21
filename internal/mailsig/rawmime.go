package mailsig

import (
	"bufio"
	"bytes"
	"encoding/base64"
	"errors"
	"io"
	"mime"
	"mime/quotedprintable"
	"net/textproto"
	"strings"
)

// An S/MIME signature covers the signed part's bytes exactly as sent, so it
// can't be checked against enmime's decoded tree. This file walks the raw
// message instead, keeping each part's original bytes.

// entity is one MIME entity: its parsed header and its raw body.
type entity struct {
	header textproto.MIMEHeader
	body   []byte
}

var errNoSMIME = errors.New("no S/MIME signature found")

// readEntity splits raw into header and body at the first empty line.
func readEntity(raw []byte) (*entity, error) {
	end, bodyAt := headerEnd(raw)
	h, err := textproto.NewReader(bufio.NewReader(bytes.NewReader(raw[:end]))).ReadMIMEHeader()
	if err != nil && !errors.Is(err, io.EOF) {
		return nil, err
	}
	return &entity{header: h, body: raw[bodyAt:]}, nil
}

// headerEnd returns where the header ends (its final line break included,
// so textproto sees a complete block) and where the body starts. A message
// with no blank line is all header.
func headerEnd(b []byte) (end, body int) {
	for i := 0; i < len(b); {
		nl := bytes.IndexByte(b[i:], '\n')
		if nl < 0 {
			return len(b), len(b)
		}
		line := b[i : i+nl]
		if len(line) == 0 || (len(line) == 1 && line[0] == '\r') {
			return i, i + nl + 1
		}
		i += nl + 1
	}
	return len(b), len(b)
}

func (e *entity) mediaType() (string, map[string]string) {
	mt, params, err := mime.ParseMediaType(e.header.Get("Content-Type"))
	if err != nil {
		// A broken Content-Type still names its type before the first ';'.
		mt, _, _ = strings.Cut(e.header.Get("Content-Type"), ";")
		mt = strings.ToLower(strings.TrimSpace(mt))
	}
	return mt, params
}

// decodedBody undoes the Content-Transfer-Encoding.
func (e *entity) decodedBody() ([]byte, error) {
	switch strings.ToLower(strings.TrimSpace(e.header.Get("Content-Transfer-Encoding"))) {
	case "base64":
		clean := bytes.Map(func(r rune) rune {
			if r == ' ' || r == '\t' || r == '\r' || r == '\n' {
				return -1
			}
			return r
		}, e.body)
		clean = bytes.TrimRight(clean, "=")
		return base64.RawStdEncoding.DecodeString(string(clean))
	case "quoted-printable":
		return io.ReadAll(quotedprintable.NewReader(bytes.NewReader(e.body)))
	}
	return e.body, nil
}

// splitMultipart returns the raw bytes of each body part between the
// boundary delimiters. Per RFC 2046 the line break before a delimiter
// belongs to the delimiter, so a part's bytes end before it.
func splitMultipart(body []byte, boundary string) [][]byte {
	if boundary == "" {
		return nil
	}
	delim := []byte("--" + boundary)
	var parts [][]byte
	start := -1 // where the current part's bytes begin
	for i := 0; i < len(body); {
		nl := bytes.IndexByte(body[i:], '\n')
		lineEnd := len(body)
		next := len(body)
		if nl >= 0 {
			lineEnd = i + nl
			next = lineEnd + 1
		}
		line := bytes.TrimRight(body[i:lineEnd], " \t\r")
		if bytes.HasPrefix(line, delim) {
			rest := line[len(delim):]
			closing := bytes.Equal(rest, []byte("--"))
			if len(rest) == 0 || closing {
				if start >= 0 {
					end := i
					// Drop the line break that belongs to this delimiter.
					if end > start && body[end-1] == '\n' {
						end--
						if end > start && body[end-1] == '\r' {
							end--
						}
					}
					parts = append(parts, body[start:end])
				}
				if closing {
					return parts
				}
				start = next
			}
		}
		i = next
	}
	return parts // no closing delimiter: keep what was complete
}

// signedMessage is what an S/MIME check needs from the raw message.
type signedMessage struct {
	// content is the signed part, canonicalised to CRLF, for a detached
	// signature; nil for opaque signed-data, which carries its content.
	content []byte
	// signature is the DER (or BER) PKCS #7 blob.
	signature []byte
}

// findSMIME walks raw for the first S/MIME signed entity, descending into
// multiparts as Detect does.
func findSMIME(raw []byte) (*signedMessage, error) {
	return findSMIMEIn(raw, 0)
}

func findSMIMEIn(raw []byte, depth int) (*signedMessage, error) {
	if depth > maxDepth {
		return nil, errNoSMIME
	}
	e, err := readEntity(raw)
	if err != nil {
		return nil, err
	}
	mt, params := e.mediaType()
	switch {
	case mt == "multipart/signed" && signedProtocol(params["protocol"]) == KindSMIME:
		parts := splitMultipart(e.body, params["boundary"])
		if len(parts) < 2 {
			return nil, errors.New("signed message has no signature part")
		}
		sigPart, err := readEntity(parts[1])
		if err != nil {
			return nil, err
		}
		sig, err := sigPart.decodedBody()
		if err != nil {
			return nil, err
		}
		return &signedMessage{content: canonicalCRLF(parts[0]), signature: sig}, nil
	case isPKCS7Mime(mt):
		der, err := e.decodedBody()
		if err != nil {
			return nil, err
		}
		if !isOpaqueSigned(params["smime-type"], der) {
			return nil, errNoSMIME
		}
		return &signedMessage{signature: der}, nil
	case strings.HasPrefix(mt, "multipart/"):
		for _, p := range splitMultipart(e.body, params["boundary"]) {
			if m, err := findSMIMEIn(p, depth+1); err == nil {
				return m, nil
			}
		}
	}
	return nil, errNoSMIME
}

// canonicalCRLF turns every bare LF into CRLF. Signers sign the canonical
// form; a message saved with Unix line endings (mbox exports, some
// archivers) has lost the CRs and would otherwise never match.
func canonicalCRLF(b []byte) []byte {
	if !bytes.Contains(b, []byte("\n")) {
		return b
	}
	out := make([]byte, 0, len(b)+bytes.Count(b, []byte("\n")))
	for i, c := range b {
		if c == '\n' && (i == 0 || b[i-1] != '\r') {
			out = append(out, '\r')
		}
		out = append(out, c)
	}
	return out
}
