package updater

import "crypto/x509"

// Hooks for internal/updater/sigstoreoracle, a separate Go module whose tests
// run sigstore-go against the verifier in sigstore.go. It lives in its own
// module so that sigstore-go and its dependencies never enter this module's
// go.mod, let alone the shipped binary.

// CheckBundle runs every check verifyBundle does on one Sigstore bundle, with
// the given trusted root.
func CheckBundle(raw, rootJSON []byte, tag, name string, digest []byte) error {
	tr, err := parseTrustedRoot(rootJSON)
	if err != nil {
		return err
	}
	return verifyBundle(raw, tr, tag, name, digest)
}

// CheckSignature runs only the signature checks, whoever signed, and returns
// the signing certificate and the signed statement.
func CheckSignature(raw, rootJSON []byte) (*x509.Certificate, []byte, error) {
	tr, err := parseTrustedRoot(rootJSON)
	if err != nil {
		return nil, nil, err
	}
	vb, err := verifySigstoreBundle(raw, tr)
	if err != nil {
		return nil, nil, err
	}
	return vb.leaf, vb.payload, nil
}

// TrustedRootJSON is the embedded Sigstore trusted root.
func TrustedRootJSON() []byte { return sigstoreTrustedRoot }
