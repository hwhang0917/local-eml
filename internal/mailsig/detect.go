// Package mailsig recognises signed email and checks S/MIME signatures
// offline.
//
// Detect says whether a message carries a PGP or S/MIME signature; it runs
// at import and the result is stored with the message. VerifySMIME checks an
// S/MIME signature against the certificate that travels inside the mail and
// Mozilla's list of email certificate authorities, which is built into the
// binary (data/smime-roots.pem). Nothing here touches the network or the
// operating system's certificate store: on Windows and macOS that store may
// go online to fetch missing certificates, which Offline mode forbids.
//
// PGP signatures are only recognised, never checked: that needs the
// sender's public key, which the mail doesn't carry.
package mailsig

import (
	"encoding/asn1"
	"mime"
	"strings"

	"github.com/jhillyerd/enmime"
)

// The kinds of signature Detect reports. The values are stored in the
// database and sent to the web app, so they must not change.
const (
	// KindPGP is PGP/MIME (RFC 3156): multipart/signed with an
	// application/pgp-signature part.
	KindPGP = "pgp"
	// KindPGPInline is a cleartext-signed body: "BEGIN PGP SIGNED MESSAGE"
	// armor in the text itself.
	KindPGPInline = "pgp-inline"
	// KindSMIME is S/MIME (RFC 8551), either multipart/signed with a
	// detached signature or opaque application/pkcs7-mime signed-data.
	KindSMIME = "smime"
)

// maxDepth bounds how far Detect and the raw walker descend into nested
// multiparts. Real mail nests a signature two or three levels deep at most
// (a mailing list wraps it in multipart/mixed); the bound keeps hostile
// input from recursing forever.
const maxDepth = 16

// Detect returns the kind of signature env carries, or "" when it is not
// signed. Only the message itself counts: a signed message forwarded as an
// attachment is the attachment's signature, not this message's.
func Detect(env *enmime.Envelope) string {
	if env == nil {
		return ""
	}
	if k := detectPart(env.Root, 0); k != "" {
		return k
	}
	if hasInlinePGP(env.Text) {
		return KindPGPInline
	}
	return ""
}

func detectPart(p *enmime.Part, depth int) string {
	if p == nil || depth > maxDepth {
		return ""
	}
	ct := strings.ToLower(p.ContentType)
	switch {
	case ct == "multipart/signed":
		if k := signedProtocol(ctParam(p, "protocol")); k != "" && hasSignaturePart(p) {
			return k
		}
	case isPKCS7Mime(ct):
		if isOpaqueSigned(ctParam(p, "smime-type"), p.Content) {
			return KindSMIME
		}
		return ""
	case !strings.HasPrefix(ct, "multipart/"):
		return ""
	}
	for c := p.FirstChild; c != nil; c = c.NextSibling {
		if k := detectPart(c, depth+1); k != "" {
			return k
		}
	}
	return ""
}

// ctParam reads a Content-Type parameter. enmime parses the type but
// doesn't keep its parameters for parts it read.
func ctParam(p *enmime.Part, name string) string {
	h := p.Header.Get("Content-Type")
	if _, params, err := mime.ParseMediaType(h); err == nil {
		return params[name]
	}
	// A header mime rejects (a duplicate or broken parameter) may still
	// name this one plainly.
	for _, f := range strings.Split(h, ";") {
		k, v, ok := strings.Cut(strings.TrimSpace(f), "=")
		if ok && strings.EqualFold(strings.TrimSpace(k), name) {
			return strings.Trim(strings.TrimSpace(v), `"`)
		}
	}
	return ""
}

// hasSignaturePart is true when a multipart/signed really carries its
// signature. Spam sometimes declares multipart/signed to look trustworthy
// and leaves the signature out; that isn't a signed message.
func hasSignaturePart(p *enmime.Part) bool {
	for c := p.FirstChild; c != nil; c = c.NextSibling {
		if signedProtocol(c.ContentType) != "" {
			return true
		}
	}
	return false
}

// signedProtocol maps multipart/signed's protocol parameter to a kind.
func signedProtocol(protocol string) string {
	switch strings.ToLower(strings.TrimSpace(protocol)) {
	case "application/pgp-signature":
		return KindPGP
	case "application/pkcs7-signature", "application/x-pkcs7-signature":
		return KindSMIME
	}
	return ""
}

func isPKCS7Mime(ct string) bool {
	return ct == "application/pkcs7-mime" || ct == "application/x-pkcs7-mime"
}

// isOpaqueSigned tells signed-data from encrypted (enveloped) data. The
// smime-type parameter says which, but older clients leave it out, so the
// content's own type is read then.
func isOpaqueSigned(smimeType string, der []byte) bool {
	switch strings.ToLower(strings.TrimSpace(smimeType)) {
	case "signed-data":
		return true
	case "":
		return contentTypeIs(der, oidSignedData)
	}
	return false
}

var oidSignedData = asn1.ObjectIdentifier{1, 2, 840, 113549, 1, 7, 2}

// contentTypeIs reads only the outer ContentInfo's type, not the content.
// ContentInfo is SEQUENCE { contentType OID, ... }; BER with an indefinite
// length (0x30 0x80) doesn't parse as DER, so its OID is read straight after
// the two header bytes.
func contentTypeIs(der []byte, oid asn1.ObjectIdentifier) bool {
	if len(der) > 2 && der[0] == 0x30 && der[1] == 0x80 {
		return oidAt(der[2:], oid)
	}
	var seq asn1.RawValue
	if _, err := asn1.Unmarshal(der, &seq); err != nil || seq.Tag != asn1.TagSequence {
		return false
	}
	return oidAt(seq.Bytes, oid)
}

func oidAt(b []byte, oid asn1.ObjectIdentifier) bool {
	var got asn1.ObjectIdentifier
	_, err := asn1.Unmarshal(b, &got)
	return err == nil && got.Equal(oid)
}

// hasInlinePGP looks for the cleartext signature armor at the start of a
// line. Quoted copies ("> -----BEGIN PGP...") in a reply don't count, and
// both the header and the signature block must be there.
func hasInlinePGP(text string) bool {
	begin := lineIndex(text, "-----BEGIN PGP SIGNED MESSAGE-----")
	return begin >= 0 && lineIndex(text[begin:], "-----BEGIN PGP SIGNATURE-----") >= 0
}

// lineIndex is the index of the first line of s that starts with prefix, or
// -1.
func lineIndex(s, prefix string) int {
	for off := 0; ; {
		i := strings.Index(s[off:], prefix)
		if i < 0 {
			return -1
		}
		at := off + i
		if at == 0 || s[at-1] == '\n' {
			return at
		}
		off = at + len(prefix)
	}
}
