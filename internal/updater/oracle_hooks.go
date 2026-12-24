package updater

// Hooks for internal/updater/sigstoreoracle, a separate Go module whose tests
// run sigstore-go against the verifier in sigstore.go. It lives in its own
// module so that sigstore-go and its dependencies never enter this module's
// go.mod, let alone the shipped binary.

// CheckBundle runs every check verifyBundle does on one Sigstore bundle,
// with the embedded trusted root.
func CheckBundle(raw []byte, tag, name string, digest []byte) error {
	tr, err := trustedRoot()
	if err != nil {
		return err
	}
	return verifyBundle(raw, tr, tag, name, digest)
}

// TrustedRootJSON is the embedded Sigstore trusted root.
func TrustedRootJSON() []byte { return sigstoreTrustedRoot }
