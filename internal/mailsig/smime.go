package mailsig

import (
	"bytes"
	"crypto/x509"
	"crypto/x509/pkix"
	_ "embed"
	"encoding/asn1"
	"encoding/pem"
	"errors"
	"fmt"
	"log/slog"
	"net/mail"
	"strings"
	"sync"
	"time"

	"github.com/smallstep/pkcs7"
)

// Status is the outcome of a signature check.
type Status string

const (
	// StatusVerified: the signature matches the message and the signer's
	// certificate chains to a certificate authority Mozilla trusts for
	// email, as of the time it was signed.
	StatusVerified Status = "verified"
	// StatusUntrusted: the signature is intact, but the certificate can't
	// be vouched for (self-signed, an unknown issuer, or not valid when the
	// message was signed).
	StatusUntrusted Status = "untrusted"
	// StatusInvalid: the message was changed after it was signed, or the
	// signature itself is broken.
	StatusInvalid Status = "invalid"
	// StatusUnreadable: the signature couldn't be read at all.
	StatusUnreadable Status = "unreadable"
	// StatusNotChecked: the signature can't be checked here. PGP needs the
	// sender's public key, which the mail doesn't carry; an old S/MIME
	// signature may use an algorithm (SHA-1, DSA, a short RSA key) that is
	// no longer safe to rely on.
	StatusNotChecked Status = "not_checked"
)

// Reason codes say why a check didn't verify. The web app turns them into
// sentences, so they must not change.
const (
	ReasonChanged       = "changed"        // content differs from what was signed
	ReasonBadSignature  = "bad_signature"  // signature math fails
	ReasonUnknownIssuer = "unknown_issuer" // issuer isn't a trusted email CA
	ReasonSelfSigned    = "self_signed"    // the signer vouched for itself
	ReasonExpired       = "expired"        // certificate not valid at signing time
	ReasonWrongUsage    = "wrong_usage"    // certificate isn't for email
	ReasonNoCertificate = "no_certificate" // signer's certificate not included
	ReasonMalformed     = "malformed"      // the signature data doesn't parse
	ReasonOldAlgorithm  = "old_algorithm"  // SHA-1, DSA or a short key
	ReasonPGP           = "pgp"            // PGP: needs the sender's key
)

// Result describes one message's signature for the viewer.
type Result struct {
	Kind   string `json:"kind"`
	Status Status `json:"status"`
	Reason string `json:"reason,omitempty"`
	// Signer is the certificate that signed, when it could be read.
	Signer *Signer `json:"signer,omitempty"`
	// SignedAt is the time the signer's software recorded, when it did.
	SignedAt *time.Time `json:"signed_at,omitempty"`
	// AddressMismatch is true when the certificate names email addresses
	// and the From address isn't one of them: someone signed, but not
	// necessarily the person the mail claims to be from.
	AddressMismatch bool `json:"address_mismatch,omitempty"`
	// WeakAlgorithm is true when the signature checked out but was made
	// with SHA-1. Collisions for SHA-1 can be bought, so a match proves
	// less than it used to; the viewer still counts it as verified, with a
	// warning. Old mail signed before ~2017 mostly looks like this.
	WeakAlgorithm bool `json:"weak_algorithm,omitempty"`
}

// Signer is the readable part of the signing certificate.
type Signer struct {
	Name      string    `json:"name,omitempty"`
	Emails    []string  `json:"emails,omitempty"`
	Org       string    `json:"org,omitempty"`
	Issuer    string    `json:"issuer,omitempty"`
	NotBefore time.Time `json:"not_before"`
	NotAfter  time.Time `json:"not_after"`
}

//go:embed data/smime-roots.pem
var rootsPEM []byte

// roots is the trust store, parsed once on first use. Tests replace it.
var roots = sync.OnceValue(func() *x509.CertPool { return parseRoots(rootsPEM) })

// parseRoots reads gen-smime-roots' PEM file. A root with an
// Email-Distrust-After header only vouches for certificates issued before
// that date, the way Thunderbird applies Mozilla's distrust dates.
func parseRoots(b []byte) *x509.CertPool {
	pool := x509.NewCertPool()
	for {
		var blk *pem.Block
		blk, b = pem.Decode(b)
		if blk == nil {
			return pool
		}
		c, err := x509.ParseCertificate(blk.Bytes)
		if err != nil {
			slog.Error("mailsig: bad root certificate", "label", blk.Headers["Label"], "err", err)
			continue
		}
		d, ok := blk.Headers["Email-Distrust-After"]
		if !ok {
			pool.AddCert(c)
			continue
		}
		after, err := time.Parse(time.RFC3339, d)
		if err != nil {
			continue // can't honour the date: leave the root out
		}
		pool.AddCertWithConstraint(c, func(chain []*x509.Certificate) error {
			if chain[0].NotBefore.After(after) {
				return fmt.Errorf("issued after the root's distrust date %s", d)
			}
			return nil
		})
	}
}

// VerifySMIME checks the S/MIME signature in the raw message. from is the
// From header, compared with the addresses the certificate names; sent is
// the Date header, the time the certificate must have been valid at when
// the signature records no signing time (zero: now).
func VerifySMIME(raw []byte, from string, sent time.Time) (res *Result) {
	res = &Result{Kind: KindSMIME}
	// Mail is untrusted input and ASN.1 parsers have panicked on it before:
	// a hostile signature must cost one unreadable badge, not the server.
	defer func() {
		if r := recover(); r != nil {
			slog.Error("mailsig: verify panic", "panic", fmt.Sprint(r))
			res = &Result{Kind: KindSMIME, Status: StatusUnreadable, Reason: ReasonMalformed}
		}
	}()
	msg, err := findSMIME(raw)
	if err != nil {
		res.Status, res.Reason = StatusUnreadable, ReasonMalformed
		return res
	}
	p7, err := pkcs7.Parse(msg.signature)
	if err != nil || len(p7.Signers) == 0 {
		res.Status, res.Reason = StatusUnreadable, ReasonMalformed
		return res
	}
	if msg.content != nil {
		p7.Content = msg.content
	}
	signer := p7.GetOnlySigner()
	if signer == nil && len(p7.Signers) > 0 {
		// Several signers: describe the first one with a certificate.
		signer = firstSignerCert(p7)
	}
	if signer == nil {
		res.Status, res.Reason = StatusUnreadable, ReasonNoCertificate
		return res
	}
	res.Signer = describe(signer)
	res.AddressMismatch = addressMismatch(from, res.Signer.Emails)

	var signedAt time.Time
	if err := p7.UnmarshalSignedAttribute(pkcs7.OIDAttributeSigningTime, &signedAt); err == nil && !signedAt.IsZero() {
		res.SignedAt = &signedAt
	}

	strength := digestStrength(p7)
	if strength == digestBroken {
		res.Status, res.Reason = StatusNotChecked, ReasonOldAlgorithm
		return res
	}
	if err := p7.Verify(); err != nil {
		res.Status, res.Reason = signatureFailure(err)
		return res
	}
	// Only a signature that matched is worth the warning.
	res.WeakAlgorithm = strength == digestWeak

	at := sent
	if res.SignedAt != nil {
		at = *res.SignedAt
	}
	if at.IsZero() {
		at = time.Now()
	}
	if err := verifyChain(signer, p7.Certificates, roots(), at); err != nil {
		res.Status, res.Reason = StatusUntrusted, chainFailure(signer, err)
		return res
	}
	res.Status = StatusVerified
	return res
}

type strength int

const (
	digestStrong strength = iota
	// digestWeak is SHA-1: still checked, and a match counts as verified
	// with a warning (Thunderbird refuses these since 2022; the person
	// chose to see old mail as verified instead).
	digestWeak
	// digestBroken is MD5: not checked at all.
	digestBroken
)

// digestStrength is the weakest hash any signer used.
func digestStrength(p7 *pkcs7.PKCS7) strength {
	worst := digestStrong
	for _, s := range p7.Signers {
		switch a := s.DigestAlgorithm.Algorithm; {
		case a.Equal(oidMD5):
			return digestBroken
		case a.Equal(pkcs7.OIDDigestAlgorithmSHA1):
			worst = digestWeak
		}
	}
	return worst
}

var oidMD5 = asn1.ObjectIdentifier{1, 2, 840, 113549, 2, 5}

func firstSignerCert(p7 *pkcs7.PKCS7) *x509.Certificate {
	// GetOnlySigner refuses more than one signer; the certificates list
	// holds them all, and the first that isn't a CA is the person.
	for _, c := range p7.Certificates {
		if !c.IsCA {
			return c
		}
	}
	return nil
}

// signatureFailure classifies an error from p7.Verify, which checks the
// digest, the signature, and that the signing time falls inside the
// certificate's validity.
func signatureFailure(err error) (Status, string) {
	var digest *pkcs7.MessageDigestMismatchError
	var timing *pkcs7.SigningTimeNotValidError
	var insecure x509.InsecureAlgorithmError
	switch {
	case errors.As(err, &digest):
		return StatusInvalid, ReasonChanged
	case errors.As(err, &timing):
		return StatusUntrusted, ReasonExpired
	case errors.As(err, &insecure), errors.Is(err, x509.ErrUnsupportedAlgorithm),
		// crypto/rsa refuses keys under 1024 bits with a plain error.
		strings.Contains(err.Error(), "keys are insecure"),
		strings.Contains(err.Error(), "unsupported algorithm"):
		// Thunderbird refuses these too; it isn't evidence of tampering.
		return StatusNotChecked, ReasonOldAlgorithm
	case strings.Contains(err.Error(), "No certificate for signer"):
		return StatusUnreadable, ReasonNoCertificate
	}
	return StatusInvalid, ReasonBadSignature
}

// verifyChain builds a chain from the signer to a trusted root, using the
// certificates the message carries as intermediates. It asks for the email
// protection usage; a certificate with no extended usage at all passes, as
// Go treats that as any usage.
func verifyChain(leaf *x509.Certificate, carried []*x509.Certificate, pool *x509.CertPool, at time.Time) error {
	inter := x509.NewCertPool()
	for _, c := range carried {
		inter.AddCert(c)
	}
	_, err := leaf.Verify(x509.VerifyOptions{
		Roots:         pool,
		Intermediates: inter,
		CurrentTime:   at,
		KeyUsages:     []x509.ExtKeyUsage{x509.ExtKeyUsageEmailProtection},
	})
	return err
}

func chainFailure(leaf *x509.Certificate, err error) string {
	var invalid x509.CertificateInvalidError
	var unknown x509.UnknownAuthorityError
	switch {
	case errors.As(err, &invalid):
		switch invalid.Reason {
		case x509.Expired:
			return ReasonExpired
		case x509.IncompatibleUsage:
			return ReasonWrongUsage
		}
	case errors.As(err, &unknown):
		// CheckSignatureFrom would demand a CA; a personal self-signed
		// certificate usually isn't one.
		if bytes.Equal(leaf.RawIssuer, leaf.RawSubject) &&
			leaf.CheckSignature(leaf.SignatureAlgorithm, leaf.RawTBSCertificate, leaf.Signature) == nil {
			return ReasonSelfSigned
		}
	}
	return ReasonUnknownIssuer
}

var oidEmailAddress = asn1.ObjectIdentifier{1, 2, 840, 113549, 1, 9, 1}

func describe(c *x509.Certificate) *Signer {
	s := &Signer{
		Name:      c.Subject.CommonName,
		Issuer:    issuerName(c.Issuer),
		NotBefore: c.NotBefore,
		NotAfter:  c.NotAfter,
	}
	if len(c.Subject.Organization) > 0 {
		s.Org = c.Subject.Organization[0]
	}
	seen := map[string]bool{}
	add := func(a string) {
		a = strings.ToLower(strings.TrimSpace(a))
		if a != "" && !seen[a] {
			seen[a] = true
			s.Emails = append(s.Emails, a)
		}
	}
	for _, a := range c.EmailAddresses {
		add(a)
	}
	// Older certificates put the address in the subject instead of the
	// subjectAltName.
	for _, n := range c.Subject.Names {
		if n.Type.Equal(oidEmailAddress) {
			if v, ok := n.Value.(string); ok {
				add(v)
			}
		}
	}
	return s
}

func issuerName(n pkix.Name) string {
	if n.CommonName != "" {
		return n.CommonName
	}
	if len(n.Organization) > 0 {
		return n.Organization[0]
	}
	return n.String()
}

// addressMismatch is true when the certificate names addresses and From
// isn't among them. A certificate with no address at all can't be
// compared, so it isn't a mismatch.
func addressMismatch(from string, certEmails []string) bool {
	if len(certEmails) == 0 {
		return false
	}
	addr := from
	if a, err := mail.ParseAddress(from); err == nil {
		addr = a.Address
	}
	addr = strings.ToLower(strings.TrimSpace(addr))
	for _, e := range certEmails {
		if e == addr {
			return false
		}
	}
	return true
}
