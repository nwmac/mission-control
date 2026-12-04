package api

import (
	"encoding/json"
	"errors"
	"net/http"
	"regexp"
	"strings"

	"workbench/backend/internal/github"
	"workbench/backend/internal/store"
)

// GitHub tokens can be added, replaced and deleted, but there is no way to read one back:
// responses are built from store.Token, which does not hold the secret.

var (
	tokenName  = regexp.MustCompile(`^[A-Za-z0-9]([A-Za-z0-9 ._-]{0,61}[A-Za-z0-9])?$`)
	tokenValue = regexp.MustCompile(`^[\x21-\x7e]{10,512}$`)
)

type tokenView struct {
	store.Token
	ProjectCount int `json:"projectCount"`
}

func (s *Server) listTokens(w http.ResponseWriter, r *http.Request) {
	tokens, err := s.Store.ListTokens(r.Context())
	if err != nil {
		s.serverError(w, err)
		return
	}
	out := []tokenView{}
	for _, t := range tokens {
		out = append(out, tokenView{t, s.tokenUsers(t.Name)})
	}
	writeJSON(w, http.StatusOK, map[string]any{"tokens": out})
}

func (s *Server) tokenUsers(name string) (n int) {
	for _, p := range s.Catalog.Projects() {
		if strings.EqualFold(p.Spec.GitHubToken, name) {
			n++
		}
	}
	return n
}

func (s *Server) createToken(w http.ResponseWriter, r *http.Request) { s.saveToken(w, r, "") }

func (s *Server) replaceToken(w http.ResponseWriter, r *http.Request) {
	s.saveToken(w, r, r.PathValue("token"))
}

// saveToken stores a token after checking with GitHub that it works. name is empty for a
// new token, which is then named in the body.
func (s *Server) saveToken(w http.ResponseWriter, r *http.Request, name string) {
	var in struct{ Name, Token string }
	// Not the decoder's message: it can quote the input.
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 8<<10)).Decode(&in) != nil {
		writeError(w, http.StatusBadRequest, "invalid request")
		return
	}
	create := name == ""
	if create {
		name = strings.TrimSpace(in.Name)
	}
	secret := strings.TrimSpace(in.Token)
	if !tokenName.MatchString(name) {
		writeError(w, http.StatusBadRequest, "The name can have up to 63 letters, digits, spaces, dots, dashes and underscores, and must start and end with a letter or digit")
		return
	}
	if !tokenValue.MatchString(secret) {
		writeError(w, http.StatusBadRequest, "That does not look like a GitHub token")
		return
	}
	who, err := s.CheckToken(r.Context(), secret)
	if errors.Is(err, github.ErrBadToken) {
		writeError(w, http.StatusBadRequest, "GitHub does not accept this token")
		return
	}
	if err != nil {
		s.Log.Warn("checking a token", "err", err)
		writeError(w, http.StatusBadGateway, "The token was not saved, because GitHub could not be asked whether it works. Try again in a moment.")
		return
	}
	if create {
		err = s.Store.CreateToken(r.Context(), name, secret, who.Login, who.Scopes)
	} else {
		err = s.Store.ReplaceToken(r.Context(), name, secret, who.Login, who.Scopes)
	}
	if errors.Is(err, store.ErrDuplicate) {
		writeError(w, http.StatusConflict, "There is already a token with this name")
		return
	}
	if s.storeError(w, err, "token") {
		return
	}
	s.Changed()
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) deleteToken(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("token")
	if n := s.tokenUsers(name); n > 0 {
		writeError(w, http.StatusConflict, "This token is used by one or more projects; choose another token for them first")
		return
	}
	if s.storeError(w, s.Store.DeleteToken(r.Context(), name), "token") {
		return
	}
	s.Changed()
	w.WriteHeader(http.StatusNoContent)
}
