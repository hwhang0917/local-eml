package server

import (
	"errors"
	"net/http"
	"strings"

	"github.com/hwhang0917/local-eml/internal/store"
)

// maxAddrLen bounds an address taken from a request (RFC 5321's limit).
const maxAddrLen = 320

// contactAddr reads ?address, writing a 400 when it is not one.
func contactAddr(w http.ResponseWriter, addr string) (string, bool) {
	addr = strings.ToLower(strings.TrimSpace(addr))
	if addr == "" || len(addr) > maxAddrLen || !strings.Contains(addr, "@") {
		http.Error(w, "invalid address", http.StatusBadRequest)
		return "", false
	}
	return addr, true
}

// handleListContacts lists everyone in the archive, most mail first.
func (s *Server) handleListContacts(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	opts := store.ContactListOptions{
		Query:       q.Get("q"),
		StarredOnly: q.Get("starred") == "1",
		WrittenTo:   q.Get("written_to") == "1",
		Sort:        q.Get("sort"),
		Order:       q.Get("order"),
		Limit:       store.ClampPageSize(intParam(q.Get("limit"), store.DefaultPageSize)),
		Offset:      intParam(q.Get("offset"), 0),
	}
	list, err := s.Store.ListContacts(r.Context(), opts)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"total":      list.Total,
		"limit":      opts.Limit,
		"offset":     opts.Offset,
		"items":      list.Items,
		"me":         list.Me,
		"me_guessed": list.MeGuessed,
	})
}

// handleGetContact serves one contact's page.
func (s *Server) handleGetContact(w http.ResponseWriter, r *http.Request) {
	addr, ok := contactAddr(w, r.URL.Query().Get("address"))
	if !ok {
		return
	}
	c, err := s.Store.GetContact(r.Context(), addr, tzOffset(r))
	if err != nil {
		writeStoreErr(w, err, store.ErrContactNotFound)
		return
	}
	writeJSON(w, http.StatusOK, c)
}

type contactStarPayload struct {
	Address string `json:"address"`
	Starred bool   `json:"starred"`
}

func (s *Server) handleStarContact(w http.ResponseWriter, r *http.Request) {
	var p contactStarPayload
	if !decodeJSON(w, r, &p) {
		return
	}
	addr, ok := contactAddr(w, p.Address)
	if !ok {
		return
	}
	if err := s.Store.SetContactStarred(r.Context(), addr, p.Starred); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

type contactMePayload struct {
	Addresses []string `json:"addresses"`
}

// maxMyAddresses bounds the "these are me" list.
const maxMyAddresses = 100

// handlePutMyAddresses replaces the user's own addresses, which the contact
// list hides. Saving one ends the guessing for good.
func (s *Server) handlePutMyAddresses(w http.ResponseWriter, r *http.Request) {
	var p contactMePayload
	if !decodeJSON(w, r, &p) {
		return
	}
	if len(p.Addresses) > maxMyAddresses {
		http.Error(w, "too many addresses", http.StatusBadRequest)
		return
	}
	for _, a := range p.Addresses {
		if _, ok := contactAddr(w, a); !ok {
			return
		}
	}
	if err := s.Store.SetMyAddresses(r.Context(), p.Addresses); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

type contactCategoryPayload struct {
	Address string `json:"address"`
	// CategoryID null clears the category.
	CategoryID *int64 `json:"category_id"`
}

// handleContactCategory files every message with the contact under one
// category, or clears it.
func (s *Server) handleContactCategory(w http.ResponseWriter, r *http.Request) {
	var p contactCategoryPayload
	if !decodeJSON(w, r, &p) {
		return
	}
	addr, ok := contactAddr(w, p.Address)
	if !ok {
		return
	}
	n, err := s.Store.SetContactCategory(r.Context(), addr, p.CategoryID)
	if errors.Is(err, store.ErrCategoryNotFound) {
		http.Error(w, "unknown category", http.StatusBadRequest)
		return
	}
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	writeJSON(w, http.StatusOK, bulkResult{Affected: n})
}

// handleGetMyAddresses serves the "My addresses" settings page.
func (s *Server) handleGetMyAddresses(w http.ResponseWriter, r *http.Request) {
	info, err := s.Store.MyAddressesWithSuggestions(r.Context())
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	writeJSON(w, http.StatusOK, info)
}
