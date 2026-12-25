package server

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"github.com/go-jose/go-jose/v4"
	"io/fs"
	"log"
	"net/http"
	"net/url"
	"path"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/HiQ-AI/fixer/internal/core"
	"github.com/coreos/go-oidc/v3/oidc"
	"golang.org/x/oauth2"
)

func (s *Server) providers(w http.ResponseWriter, r *http.Request) {
	cfg := s.config()
	has, err := s.svc.HasAdmin(r.Context())
	if err != nil {
		writeErr(w, err)
		return
	}
	out := map[string]any{"dingtalk": cfg.DingTalk.Enabled(), "corp_id": cfg.DingTalk.CorpID, "oidc": "", "needs_setup": !has}
	if cfg.OIDC.Enabled() {
		name := cfg.OIDC.Name
		if name == "" {
			name = "OIDC"
		}
		out["oidc"] = name
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) secureCookie(r *http.Request) bool {
	if strings.HasPrefix(s.BaseURL(), "https://") {
		return true
	}
	if r != nil {
		if r.TLS != nil {
			return true
		}
		if proto := strings.TrimSpace(strings.Split(r.Header.Get("X-Forwarded-Proto"), ",")[0]); strings.EqualFold(proto, "https") {
			return true
		}
	}
	return false
}

func (s *Server) startSession(w http.ResponseWriter, r *http.Request, m core.Member) error {
	raw, err := s.svc.CreateSession(r.Context(), m.ID)
	if err != nil {
		return err
	}
	http.SetCookie(w, &http.Cookie{
		Name: sessionCookie, Value: raw, Path: "/", HttpOnly: true, Secure: s.secureCookie(r),
		SameSite: http.SameSiteLaxMode, Expires: time.Now().Add(30 * 24 * time.Hour),
	})
	return nil
}

func (s *Server) tokenLogin(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Token string `json:"token"`
	}
	if err := readJSON(r, &in); err != nil {
		writeErr(w, err)
		return
	}
	m, err := s.svc.MemberByToken(r.Context(), strings.TrimSpace(in.Token))
	if err != nil {
		writeErr(w, err)
		return
	}
	if m.Kind != "human" {
		writeErr(w, core.Forbidden("agent 令牌不能登录网页"))
		return
	}
	if err := s.startSession(w, r, m); err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, m)
}

func (s *Server) logout(w http.ResponseWriter, r *http.Request) {
	if c, err := r.Cookie(sessionCookie); err == nil {
		if err := s.svc.DeleteSession(r.Context(), c.Value); err != nil {
			writeErr(w, err)
			return
		}
	}
	http.SetCookie(w, &http.Cookie{Name: sessionCookie, Value: "", Path: "/", HttpOnly: true, Secure: s.secureCookie(r), SameSite: http.SameSiteLaxMode, MaxAge: -1})
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) setup(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Token string `json:"token"`
		Name  string `json:"name"`
	}
	if err := readJSON(r, &in); err != nil {
		writeErr(w, err)
		return
	}
	s.setupMu.Lock()
	ok := s.setupToken != "" && subtle.ConstantTimeCompare([]byte(s.setupToken), []byte(in.Token)) == 1
	s.setupMu.Unlock()
	if !ok {
		writeErr(w, core.Forbidden("初始化链接无效或已使用"))
		return
	}
	m, err := s.svc.Setup(r.Context(), strings.TrimSpace(in.Name))
	if err != nil {
		writeErr(w, err)
		return
	}
	s.setupMu.Lock()
	s.setupToken = ""
	s.setupMu.Unlock()
	if err := s.startSession(w, r, m); err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, m)
}

const stateCookie = "fixer_oauth_state"

const bindPrefix = "bind."

func (s *Server) newState(w http.ResponseWriter, r *http.Request) (string, bool) {
	state := randomHex(16)
	if r.URL.Query().Get("bind") == "1" {
		if s.currentMember(r) == nil {
			return "", false
		}
		state = bindPrefix + state
	}
	http.SetCookie(w, &http.Cookie{Name: stateCookie, Value: state, Path: "/auth/", HttpOnly: true, Secure: s.secureCookie(r), SameSite: http.SameSiteLaxMode, MaxAge: 600})
	return state, true
}

func checkState(r *http.Request, got string) error {
	c, err := r.Cookie(stateCookie)
	if err != nil || got == "" || subtle.ConstantTimeCompare([]byte(c.Value), []byte(got)) != 1 {
		return core.BadRequest("bad_state", "登录状态无效，请重新登录")
	}
	return nil
}

func (s *Server) currentMember(r *http.Request) *core.Member {
	c, err := r.Cookie(sessionCookie)
	if err != nil {
		return nil
	}
	m, err := s.svc.MemberBySession(r.Context(), c.Value)
	if err != nil {
		return nil
	}
	return &m
}

func (s *Server) finishLogin(w http.ResponseWriter, r *http.Request, id core.Identity, redirect, bind bool) {
	if id.Subject == "" {
		s.loginFailed(w, r, errors.New("empty subject"), redirect)
		return
	}
	if bind {
		s.finishBind(w, r, id, redirect)
		return
	}
	m, err := s.svc.LoginIdentity(r.Context(), id)
	if err != nil {
		s.loginFailed(w, r, err, redirect)
		return
	}
	if err := s.startSession(w, r, m); err != nil {
		s.loginFailed(w, r, err, redirect)
		return
	}
	if redirect {
		http.Redirect(w, r, "/", http.StatusFound)
		return
	}
	writeJSON(w, http.StatusOK, m)
}

func (s *Server) finishBind(w http.ResponseWriter, r *http.Request, id core.Identity, redirect bool) {
	cur := s.currentMember(r)
	if cur == nil {
		s.loginFailed(w, r, core.Unauthorized(), redirect)
		return
	}
	m, err := s.svc.BindIdentity(r.Context(), core.Actor{Member: *cur}, id)
	if err != nil {
		s.failTo(w, r, err, redirect, "/settings", "bind_failed")
		return
	}
	if redirect {
		http.Redirect(w, r, "/settings?bound="+id.Provider, http.StatusFound)
		return
	}
	writeJSON(w, http.StatusOK, m)
}

func (s *Server) loginFailed(w http.ResponseWriter, r *http.Request, err error, redirect bool) {
	s.failTo(w, r, err, redirect, "/login", "login_failed")
}

func (s *Server) failTo(w http.ResponseWriter, r *http.Request, err error, redirect bool, page, fallback string) {
	if !redirect {
		writeErr(w, err)
		return
	}
	var ce *core.Error
	code := fallback
	if errors.As(err, &ce) {
		code = ce.Code
	} else {
		log.Printf("%s: %v", fallback, err)
	}
	http.Redirect(w, r, page+"?error="+url.QueryEscape(code), http.StatusFound)
}

func (s *Server) startAuth(w http.ResponseWriter, r *http.Request, target func(state string) (string, error)) {
	state, ok := s.newState(w, r)
	if !ok {
		http.Redirect(w, r, "/login", http.StatusFound)
		return
	}
	u, err := target(state)
	if err != nil {
		s.loginFailed(w, r, err, true)
		return
	}
	http.Redirect(w, r, u, http.StatusFound)
}

func (s *Server) dingtalkStart(w http.ResponseWriter, r *http.Request) {
	dt := s.dingtalk()
	if dt == nil {
		writeErr(w, core.NotFound("服务端没有配置钉钉登录"))
		return
	}
	s.startAuth(w, r, func(state string) (string, error) {
		return dt.authURL(s.BaseURL()+"/auth/dingtalk/callback", state), nil
	})
}

func (s *Server) dingtalkCallback(w http.ResponseWriter, r *http.Request) {
	dt := s.dingtalk()
	if dt == nil {
		writeErr(w, core.NotFound("服务端没有配置钉钉登录"))
		return
	}
	q := r.URL.Query()
	if err := checkState(r, q.Get("state")); err != nil {
		s.loginFailed(w, r, err, true)
		return
	}
	code := q.Get("authCode")
	if code == "" {
		code = q.Get("code")
	}
	id, err := dt.loginByOAuth(r.Context(), code)
	if err != nil {
		s.loginFailed(w, r, err, true)
		return
	}
	s.finishLogin(w, r, id, true, strings.HasPrefix(q.Get("state"), bindPrefix))
}

func (s *Server) dingtalkInApp(w http.ResponseWriter, r *http.Request) {
	dt := s.dingtalk()
	if dt == nil {
		writeErr(w, core.NotFound("服务端没有配置钉钉登录"))
		return
	}
	var in struct {
		Code string `json:"code"`
		Bind bool   `json:"bind"`
	}
	if err := readJSON(r, &in); err != nil {
		writeErr(w, err)
		return
	}
	id, err := dt.loginInApp(r.Context(), in.Code)
	if err != nil {
		writeErr(w, err)
		return
	}
	s.finishLogin(w, r, id, false, in.Bind)
}

type oidcClient struct {
	cfg      OIDCConfig
	mu       sync.Mutex
	provider *oidc.Provider
}

func (o *oidcClient) load(ctx context.Context, redirect string) (*oidc.Provider, *oauth2.Config, error) {
	o.mu.Lock()
	defer o.mu.Unlock()
	if o.provider == nil {
		p, err := oidc.NewProvider(ctx, o.cfg.Issuer)
		if err != nil {
			return nil, nil, err
		}
		o.provider = p
	}
	return o.provider, &oauth2.Config{
		ClientID: o.cfg.ClientID, ClientSecret: o.cfg.ClientSecret, Endpoint: o.provider.Endpoint(),
		RedirectURL: redirect, Scopes: []string{oidc.ScopeOpenID},
	}, nil
}

func (s *Server) oidcStart(w http.ResponseWriter, r *http.Request) {
	oc := s.oidcClient()
	if oc == nil {
		writeErr(w, core.NotFound("服务端没有配置 OIDC 登录"))
		return
	}
	s.startAuth(w, r, func(state string) (string, error) {
		_, conf, err := oc.load(r.Context(), s.BaseURL()+"/auth/oidc/callback")
		if err != nil {
			return "", err
		}
		verifier, nonce := oauth2.GenerateVerifier(), randomHex(24)
		http.SetCookie(w, &http.Cookie{Name: "fixer_oidc", Value: verifier + "." + nonce, Path: "/auth/oidc/callback", HttpOnly: true, Secure: s.secureCookie(r), SameSite: http.SameSiteLaxMode, MaxAge: 600})
		return conf.AuthCodeURL(state, oauth2.S256ChallengeOption(verifier), oidc.Nonce(nonce)), nil
	})
}

func (s *Server) oidcCallback(w http.ResponseWriter, r *http.Request) {
	oc := s.oidcClient()
	if oc == nil {
		writeErr(w, core.NotFound("服务端没有配置 OIDC 登录"))
		return
	}
	q := r.URL.Query()
	if err := checkState(r, q.Get("state")); err != nil {
		s.loginFailed(w, r, err, true)
		return
	}
	provider, conf, err := oc.load(r.Context(), s.BaseURL()+"/auth/oidc/callback")
	if err != nil {
		s.loginFailed(w, r, err, true)
		return
	}
	cookie, err := r.Cookie("fixer_oidc")
	if err != nil {
		s.loginFailed(w, r, core.Unauthorized(), true)
		return
	}
	verifier, nonce, ok := strings.Cut(cookie.Value, ".")
	if !ok || nonce == "" {
		s.loginFailed(w, r, core.Unauthorized(), true)
		return
	}
	http.SetCookie(w, &http.Cookie{Name: "fixer_oidc", Path: "/auth/oidc/callback", HttpOnly: true, Secure: s.secureCookie(r), SameSite: http.SameSiteLaxMode, MaxAge: -1})
	tok, err := conf.Exchange(r.Context(), q.Get("code"), oauth2.VerifierOption(verifier))
	if err != nil {
		s.loginFailed(w, r, err, true)
		return
	}
	raw, ok := tok.Extra("id_token").(string)
	if !ok {
		s.loginFailed(w, r, errors.New("no id_token"), true)
		return
	}
	idt, err := provider.Verifier(&oidc.Config{ClientID: oc.cfg.ClientID}).Verify(r.Context(), raw)
	if err != nil {
		s.loginFailed(w, r, err, true)
		return
	}
	if idt.Nonce != nonce {
		s.loginFailed(w, r, core.Unauthorized(), true)
		return
	}
	s.finishLogin(w, r, core.Identity{Provider: "oidc", Issuer: idt.Issuer, Subject: idt.Subject}, true, strings.HasPrefix(q.Get("state"), bindPrefix))
}

func (s *Server) signedDeviceMember(r *http.Request, oc *oidcClient, raw string) (core.Member, error) {
	signed, err := jose.ParseSignedCompact(raw, []jose.SignatureAlgorithm{jose.RS256})
	if err != nil || signed.Signatures[0].Protected.ExtraHeaders[jose.HeaderType] != "at+jwt" {
		return core.Member{}, core.Unauthorized()
	}
	provider, _, err := oc.load(r.Context(), "")
	if err != nil {
		return core.Member{}, err
	}
	t, err := provider.Verifier(&oidc.Config{ClientID: s.BaseURL(), SupportedSigningAlgs: []string{oidc.RS256}}).Verify(r.Context(), raw)
	if err != nil {
		return core.Member{}, core.Unauthorized()
	}
	var claims struct {
		ClientID string `json:"client_id"`
		Scope    string `json:"scope"`
	}
	if t.Claims(&claims) != nil || claims.ClientID != "fixer-cli" || !slices.Contains(strings.Fields(claims.Scope), "fixer") {
		return core.Member{}, core.Unauthorized()
	}
	return s.svc.MemberByOIDC(r.Context(), t.Issuer, t.Subject)
}

func (s *Server) deviceMember(r *http.Request, oc *oidcClient, raw string) (core.Member, error) {
	if strings.Contains(raw, ".") {
		return s.signedDeviceMember(r, oc, raw)
	}
	if raw == "" {
		return core.Member{}, core.Unauthorized()
	}
	ctx, cancel := context.WithTimeout(r.Context(), s.http.Timeout)
	defer cancel()
	provider, conf, err := oc.load(ctx, "")
	if err != nil {
		return core.Member{}, err
	}
	var metadata struct {
		Introspection string `json:"introspection_endpoint"`
	}
	if err := provider.Claims(&metadata); err != nil {
		return core.Member{}, err
	}
	form := url.Values{"token": {raw}, "token_type_hint": {"access_token"}}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, metadata.Introspection, strings.NewReader(form.Encode()))
	if err != nil {
		return core.Member{}, err
	}
	req.SetBasicAuth(url.QueryEscape(conf.ClientID), url.QueryEscape(conf.ClientSecret))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	client := *s.http
	client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	resp, err := client.Do(req)
	if err != nil {
		return core.Member{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return core.Member{}, &core.Error{Status: http.StatusBadGateway, Code: "introspection_failed", Message: resp.Status}
	}
	var token struct {
		Active   bool   `json:"active"`
		Issuer   string `json:"iss"`
		Type     string `json:"token_type"`
		ClientID string `json:"client_id"`
		Scope    string `json:"scope"`
		Audience string `json:"aud"`
		Subject  string `json:"sub"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&token); err != nil {
		return core.Member{}, err
	}
	if !token.Active || token.Issuer != oc.cfg.Issuer || token.Type != "Bearer" || token.ClientID != "fixer-cli" ||
		token.Scope != "fixer" || token.Audience != s.BaseURL() || token.Subject == "" {
		return core.Member{}, core.Unauthorized()
	}
	return s.svc.MemberByOIDC(ctx, oc.cfg.Issuer, token.Subject)
}

func (s *Server) static() http.Handler {
	files := http.FileServer(http.FS(s.web))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p := strings.TrimPrefix(path.Clean(r.URL.Path), "/")
		if p != "" {
			if _, err := fs.Stat(s.web, p); err == nil {
				if strings.HasPrefix(p, "assets/") {
					w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
				}
				files.ServeHTTP(w, r)
				return
			}
		}
		body, err := fs.ReadFile(s.web, "index.html")
		if err != nil {
			http.Error(w, "web ui not built", http.StatusNotFound)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "no-cache")
		w.Header().Set("Content-Security-Policy", "frame-ancestors 'self'")
		w.Write(body)
	})
}
