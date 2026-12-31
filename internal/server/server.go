package server

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/HiQ-AI/fixer/internal/core"
)

type Server struct {
	svc     *core.Service
	version string
	cfgPath string
	web     fs.FS
	http    *http.Client

	mu   sync.RWMutex
	cfg  Config
	dt   *dingtalk
	oidc *oidcClient

	setupMu    sync.Mutex
	setupToken string

	notifyWG sync.WaitGroup
}

func New(svc *core.Service, cfg Config, cfgPath string, web fs.FS, version string) *Server {
	s := &Server{svc: svc, version: version, cfgPath: cfgPath, web: web, http: &http.Client{Timeout: 20 * time.Second}}
	s.apply(cfg)
	return s
}

func (s *Server) apply(cfg Config) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.cfg = cfg
	s.dt = nil
	if cfg.DingTalk.Enabled() {
		s.dt = newDingTalk(cfg.DingTalk, s.http)
	}
	s.oidc = nil
	if cfg.OIDC.Enabled() {
		s.oidc = &oidcClient{cfg: cfg.OIDC}
	}
}

func (s *Server) config() Config {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.cfg
}

func (s *Server) dingtalk() *dingtalk {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.dt
}

func (s *Server) oidcClient() *oidcClient {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.oidc
}

func (s *Server) BaseURL() string {
	cfg := s.config()
	if cfg.BaseURL != "" {
		return strings.TrimRight(cfg.BaseURL, "/")
	}
	listen := cfg.Listen
	if strings.HasPrefix(listen, ":") {
		listen = "localhost" + listen
	}
	return "http://" + listen
}

func (s *Server) SetupLink(ctx context.Context) (string, error) {
	has, err := s.svc.HasAdmin(ctx)
	if err != nil || has {
		return "", err
	}
	s.setupMu.Lock()
	defer s.setupMu.Unlock()
	s.setupToken = randomHex(16)
	return s.BaseURL() + "/setup?token=" + s.setupToken, nil
}

func randomHex(n int) string {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	return hex.EncodeToString(b)
}

func (s *Server) Run(ctx context.Context, listen string) error {
	if cfg := s.config().OIDC; cfg.Enabled() {
		if _, err := s.svc.DB.ExecContext(ctx, `UPDATE members SET oidc_issuer = ? WHERE oidc_sub IS NOT NULL AND oidc_issuer IS NULL`, cfg.Issuer); err != nil {
			return err
		}
	}
	srv := &http.Server{Addr: listen, Handler: s.Handler(), ReadHeaderTimeout: 10 * time.Second}
	go s.sweepLoop(ctx)
	errc := make(chan error, 1)
	go func() { errc <- srv.ListenAndServe() }()
	select {
	case err := <-errc:
		return err
	case <-ctx.Done():
		shut, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		err := srv.Shutdown(shut)
		done := make(chan struct{})
		go func() {
			s.notifyWG.Wait()
			close(done)
		}()
		select {
		case <-done:
		case <-shut.Done():
			log.Printf("warn: timed out waiting for pending notifications")
		}
		return err
	}
}

func (s *Server) sweepLoop(ctx context.Context) {
	t := time.NewTicker(5 * time.Minute)
	defer t.Stop()
	for {
		notices, err := s.svc.Sweep(ctx)
		if err != nil {
			log.Printf("sweep: %v", err)
		}
		s.notify(notices)
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}

type ctxKey struct{}

func actorFrom(r *http.Request) core.Actor {
	return r.Context().Value(ctxKey{}).(core.Actor)
}

const sessionCookie = "fixer_session"

func (s *Server) authenticate(r *http.Request) (core.Member, error) {
	if h := r.Header.Get("Authorization"); strings.HasPrefix(h, "Bearer ") {
		raw := strings.TrimPrefix(h, "Bearer ")
		if oc := s.oidcClient(); oc != nil && oc.cfg.ClientID == "fixer-web" && !(len(raw) == 51 && strings.HasPrefix(raw, "fx_")) {
			return s.deviceMember(r, oc, raw)
		}
		return s.svc.MemberByToken(r.Context(), raw)
	}
	c, err := r.Cookie(sessionCookie)
	if err != nil {
		return core.Member{}, core.Unauthorized()
	}
	return s.svc.MemberBySession(r.Context(), c.Value)
}

func (s *Server) auth(next func(http.ResponseWriter, *http.Request)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		m, err := s.authenticate(r)
		if err != nil {
			writeErr(w, err)
			return
		}
		a := core.Actor{Member: m, Subagent: strings.TrimSpace(r.Header.Get("X-Fixer-As"))}
		next(w, r.WithContext(context.WithValue(r.Context(), ctxKey{}, a)))
	}
}

func (s *Server) admin(next func(http.ResponseWriter, *http.Request)) http.HandlerFunc {
	return s.auth(func(w http.ResponseWriter, r *http.Request) {
		if !actorFrom(r).IsAdmin {
			writeErr(w, core.Forbidden("需要管理员"))
			return
		}
		next(w, r)
	})
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(v); err != nil {
		log.Printf("write response: %v", err)
	}
}

func writeErr(w http.ResponseWriter, err error) {
	var ce *core.Error
	if errors.As(err, &ce) {
		writeJSON(w, ce.Status, ce)
		return
	}
	log.Printf("internal error: %v", err)
	writeJSON(w, http.StatusInternalServerError, core.Error{Code: "internal", Message: "服务器内部错误"})
}

func readJSON(r *http.Request, v any) error {
	if !strings.HasPrefix(r.Header.Get("Content-Type"), "application/json") {
		return core.BadRequest("bad_request", "请求需要 application/json")
	}
	dec := json.NewDecoder(http.MaxBytesReader(nil, r.Body, 1<<20))
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		return core.BadRequest("bad_request", "请求格式错误：%v", err)
	}
	return nil
}

func safeNotice(n core.Notice) core.Notice {
	if n.Confidential {
		n.Title = core.HiddenNoticeTitle
		n.Body = ""
	}
	return n
}

var notifyBackoffs = []time.Duration{0, 100 * time.Millisecond, 500 * time.Millisecond}

func retrySend(ctx context.Context, fn func() error) error {
	var err error
	for i, wait := range notifyBackoffs {
		if i > 0 {
			timer := time.NewTimer(wait)
			select {
			case <-ctx.Done():
				timer.Stop()
				return ctx.Err()
			case <-timer.C:
			}
		}
		if err = fn(); err == nil {
			return nil
		}
	}
	return err
}

func (s *Server) notify(notices []core.Notice) {
	if len(notices) == 0 {
		return
	}
	cfg := s.config()
	dt := s.dingtalk()
	base := s.BaseURL()
	s.notifyWG.Add(1)
	go func() {
		defer s.notifyWG.Done()
		ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
		defer cancel()
		for _, n := range notices {
			n = safeNotice(n)
			link := base + "/tasks/" + n.Ref
			title := noticeTitle(n)
			if dt != nil && cfg.DingTalk.AgentID != 0 && n.To.DingTalkUserID != "" {
				md := fmt.Sprintf("### %s\n\n%s\n\n%s", title, noticeFrom(n), n.Body)
				if err := retrySend(ctx, func() error {
					return dt.workNotice(ctx, n.To.DingTalkUserID, title, md, link)
				}); err != nil {
					log.Printf("warn: dingtalk notice %s to %s failed after retries: %v", n.Ref, n.To.Name, err)
				}
			}
			if cfg.Webhook.URL != "" {
				if err := retrySend(ctx, func() error {
					return s.postWebhook(ctx, cfg.Webhook.URL, n, title, link)
				}); err != nil {
					log.Printf("warn: webhook %s to %s failed after retries: %v", n.Ref, n.To.Name, err)
				}
			}
		}
	}()
}

func noticeTitle(n core.Notice) string {
	prefix := map[string]string{
		"turn":          "轮到你",
		"accept":        "待你验收",
		"sent_back":     "被退回",
		"chase":         "该追了",
		"escalate":      "催了两次没回",
		"escalate_wait": "等人追了两次没回",
		"finished":      "已完成",
		"cancelled":     "已作废",
		"chased":        "催办",
		"returned":      "被交回",
		"awaited":       "在等你",
		"wait_answered": "待回已答复",
		"mentioned":     "@了你",
	}[n.Kind]
	return prefix + "：" + n.Ref + " " + n.Title
}

func noticeFrom(n core.Notice) string {
	switch n.Kind {
	case "chase":
		return "回查时间到了"
	case "finished":
		return n.From + " 完成"
	case "cancelled":
		return n.From + " 作废"
	case "chased":
		return n.From + " 催办"
	case "escalate_wait":
		return n.From + " 追了两次没有回音，需要你决定"
	case "escalate":
		return n.From + " 被催两次没有回复"
	case "sent_back":
		return n.From + " 退回"
	case "returned":
		return n.From + " 交回"
	case "awaited":
		return n.From + " 在等你"
	case "wait_answered":
		return n.From + " 已答复待回项"
	case "mentioned":
		return n.From + " @了你"
	default:
		return n.From + " 交来"
	}
}

func (s *Server) postWebhook(ctx context.Context, url string, n core.Notice, title, link string) error {
	body, err := json.Marshal(map[string]any{
		"event":           n.Kind,
		"task":            n.Ref,
		"title":           title,
		"task_title":      n.Title,
		"from":            n.From,
		"to":              n.To.Name,
		"dingtalk_userid": n.To.DingTalkUserID,
		"email":           n.To.Email,
		"body":            n.Body,
		"url":             link,
		"at":              time.Now().UTC().Format(time.RFC3339),
	})
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, strings.NewReader(string(body)))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := s.http.Do(req)
	if err != nil {
		return err
	}
	resp.Body.Close()
	if resp.StatusCode >= 300 {
		return fmt.Errorf("status %s", resp.Status)
	}
	return nil
}
