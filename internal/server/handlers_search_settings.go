package server

import (
	"net/http"
)

// SoundSettingKey turns the library's "N more by pronunciation" line on or
// off ("off"; anything else, including unset, is on). Typing by:sound works
// either way.
const SoundSettingKey = "search_sound"

type searchSettings struct {
	// Sound offers matches by pronunciation (pinyin, Japanese readings)
	// under the results.
	Sound bool `json:"sound"`
	// Japanese is the optional reading pack, reported on GET only.
	Japanese *japaneseStatus `json:"japanese,omitempty"`
}

func (s *Server) soundOffered(r *http.Request) (bool, error) {
	v, err := s.Store.GetSetting(r.Context(), SoundSettingKey)
	return v != "off", err
}

func (s *Server) handleGetSearchSettings(w http.ResponseWriter, r *http.Request) {
	on, err := s.soundOffered(r)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	ja, err := s.japaneseStatus(r.Context())
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	writeJSON(w, http.StatusOK, searchSettings{Sound: on, Japanese: &ja})
}

func (s *Server) handlePutSearchSettings(w http.ResponseWriter, r *http.Request) {
	var p searchSettings
	if !decodeJSON(w, r, &p) {
		return
	}
	p.Japanese = nil
	v := "on"
	if !p.Sound {
		v = "off"
	}
	if err := s.Store.SetSetting(r.Context(), SoundSettingKey, v); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	writeJSON(w, http.StatusOK, p)
}
