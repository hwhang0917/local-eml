package mailauth

import (
	"net/url"

	"github.com/hwhang0917/local-eml/internal/experiment"
)

// Microsoft signs in to every kind of Microsoft account: personal
// (Outlook.com, Hotmail, Live) and work or school (Microsoft 365).
//
// Its client ID is Local Eml's app registration in Microsoft Entra (App
// registrations → Local Eml), a public client for any organization and
// personal accounts, with the redirect http://localhost and public client
// flows on. It is not a secret: anyone can read it from the sign-in URL.
// LOCAL_EML_MS_CLIENT_ID swaps in another registration, for example a
// company whose tenant only allows its own apps.
//
// The IMAP permission isn't preconfigured on the registration, so it is
// asked for at sign-in (Scopes), with a refresh token so background sync
// keeps working and the address the account signed in with.
var Microsoft = &Provider{
	ID:              "microsoft",
	Name:            "microsoft",
	authURL:         MicrosoftAuthority + "/authorize",
	tokenURL:        MicrosoftAuthority + "/token",
	deviceURL:       MicrosoftAuthority + "/devicecode",
	Scopes:          "https://outlook.office.com/IMAP.AccessAsUser.All offline_access openid email",
	defaultClientID: MicrosoftClientID,
	clientIDEnv:     "LOCAL_EML_MS_CLIENT_ID",
	scopeOnToken:    true,
	authParams: url.Values{
		"response_mode": {"query"},
		// Always show the account picker, so someone with several accounts
		// signed in to the browser picks the mailbox on purpose.
		"prompt": {"select_account"},
	},
	// Microsoft allows http://localhost on any port for public clients.
	redirectHost: "localhost",
	IMAPHost:     "outlook.office365.com",
	IMAPPort:     993,
}

// MicrosoftClientID is the Application (client) ID of Local Eml's
// Microsoft Entra registration.
const MicrosoftClientID = "da50fc80-b736-4c1d-a117-82c1f63d814d"

// MicrosoftAuthority is Microsoft's sign-in endpoint for every account kind.
const MicrosoftAuthority = "https://login.microsoftonline.com/common/oauth2/v2.0"

// Google signs in to a Google account (Gmail, Google Workspace).
//
// It asks for gmail.readonly and the mailbox is read over the Gmail API
// (importer/source_gmail.go), not IMAP: Gmail's IMAP only accepts the
// full-access https://mail.google.com/ scope ("read, write, send and
// permanently delete"), which a read-only archive shouldn't ask for.
// IMAPHost still names the account like a password Gmail profile, so both
// land in the same place in the folder view; no token is sent to it.
//
// It sits behind the gmail-oauth experiment (see package experiment):
// gmail.readonly is a restricted scope, so until Google has verified the
// app only the test users of its Google Cloud project can sign in, after
// an "unverified app" warning.
//
// The client is a Google Cloud OAuth client of type "Desktop app", in a
// project with the Gmail API turned on. Google gives such a client a
// "secret" too; for an installed app it isn't secret (it ships in every
// copy) and Google says so. Both are built in (GoogleClientID, and
// GoogleClientSecret at build time); LOCAL_EML_GOOGLE_CLIENT_ID and
// LOCAL_EML_GOOGLE_CLIENT_SECRET swap in another client.
var Google = &Provider{
	ID:                  "google",
	Name:                "google",
	authURL:             "https://accounts.google.com/o/oauth2/v2/auth",
	tokenURL:            "https://oauth2.googleapis.com/token",
	revokeURL:           "https://oauth2.googleapis.com/revoke",
	Scopes:              GoogleScopes,
	defaultClientID:     GoogleClientID,
	clientIDEnv:         "LOCAL_EML_GOOGLE_CLIENT_ID",
	defaultClientSecret: &GoogleClientSecret,
	clientSecretEnv:     "LOCAL_EML_GOOGLE_CLIENT_SECRET",
	authParams: url.Values{
		// A refresh token for background sync, sent on every sign-in
		// (Google only sends one with consent), and the account picker.
		"access_type": {"offline"},
		"prompt":      {"consent select_account"},
	},
	// Google's guidance for desktop apps is the loopback IP, not the name.
	redirectHost: "127.0.0.1",
	IMAPHost:     "imap.gmail.com",
	IMAPPort:     993,
	enabled:      func() bool { return experiment.Enabled(experiment.GmailOAuth) },
}

// GoogleScopes: read mail through the Gmail API, and the address the
// account signed in with.
const GoogleScopes = "https://www.googleapis.com/auth/gmail.readonly openid email"

// GoogleClientID is Local Eml's Google Cloud "Desktop app" OAuth client
// (project local-eml). It identifies the app and is not a secret.
const GoogleClientID = "480276367727-g72d7o4kl6bgntn6pf1vvcc6v85s31a6.apps.googleusercontent.com"

// GoogleClientSecret is that client's "secret". Google says an installed
// app's secret can't be kept secret (it ships in every copy), but it is
// still kept out of the source: GitHub and Google scan public code for it,
// and Google may disable a client whose secret turns up there. Release
// builds set it from the GOOGLE_CLIENT_SECRET Actions secret:
//
//	-ldflags "-X github.com/hwhang0917/local-eml/internal/mailauth.GoogleClientSecret=..."
//
// `make build` passes LOCAL_EML_GOOGLE_CLIENT_SECRET the same way; at run
// time that variable also works, so a plain `go build` can sign in too.
var GoogleClientSecret = ""

// Providers lists every provider, in the order the import form shows them.
var Providers = []*Provider{Microsoft, Google}

// ByID returns the provider whose ID is id, or nil (a password profile).
func ByID(id string) *Provider {
	for _, p := range Providers {
		if p.ID == id {
			return p
		}
	}
	return nil
}
