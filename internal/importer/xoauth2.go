package importer

import "errors"

// xoauth2Client is the SASL XOAUTH2 mechanism Microsoft and Google use for
// IMAP with an OAuth access token:
// https://learn.microsoft.com/exchange/client-developer/legacy-protocols/how-to-authenticate-an-imap-pop-smtp-application-by-using-oauth
//
// The initial response is "user=<addr>^Aauth=Bearer <token>^A^A". On a bad
// token the server sends one challenge (a JSON error) and expects an empty
// reply, after which the command fails with the server's message.
type xoauth2Client struct {
	user, token string
}

func (c xoauth2Client) Start() (string, []byte, error) {
	if c.user == "" || c.token == "" {
		return "", nil, errors.New("xoauth2: username and access token are required")
	}
	return "XOAUTH2", []byte("user=" + c.user + "\x01auth=Bearer " + c.token + "\x01\x01"), nil
}

func (c xoauth2Client) Next(challenge []byte) ([]byte, error) {
	return []byte{}, nil
}
