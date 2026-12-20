package cli

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"

	"github.com/HiQ-AI/fixer/internal/core"
	"github.com/coreos/go-oidc/v3/oidc"
	"github.com/gofrs/flock"
	"github.com/spf13/cobra"
	"golang.org/x/oauth2"
)

func (a *app) whoCmd() *cobra.Command {
	return &cobra.Command{Use: "whoami", Args: cobra.NoArgs, RunE: func(cmd *cobra.Command, args []string) error {
		c, err := a.client()
		if err != nil {
			return err
		}
		return a.identity(c)
	}}
}

func (c *client) me() (core.Member, json.RawMessage, error) {
	var data struct{ Member core.Member }
	raw, err := c.get("/api/me", nil, &data)
	return data.Member, raw, err
}

func (a *app) doctorCmd() *cobra.Command {
	return &cobra.Command{Use: "doctor", Args: cobra.NoArgs, RunE: func(cmd *cobra.Command, args []string) error {
		type check struct {
			OK   any `json:"ok"`
			Next any `json:"next"`
		}
		pass := check{true, nil}
		login := check{false, "fixer login"}
		checks := map[string]check{"config": pass, "network": {nil, "检查服务地址和网络"}, "identity": login}
		report := map[string]any{"tool": "fixer", "ok": false, "checks": checks}
		fail := func(code string) error {
			report["code"] = code
			if a.jsonOut {
				if err := json.NewEncoder(a.out).Encode(report); err != nil {
					return err
				}
			}
			return errors.New(code)
		}
		c, err := a.client()
		if err != nil {
			if _, statErr := os.Stat(a.configPath); os.IsNotExist(statErr) {
				return fail("NOT_LOGGED_IN")
			}
			checks["config"] = check{false, "检查 fixer 配置"}
			checks["identity"] = check{nil, "fixer login"}
			return fail("CONFIG_ERROR")
		}
		member, _, err := c.me()
		if err != nil {
			var api *apiError
			if errors.As(err, &api) {
				checks["network"] = pass
				if api.Code == "unauthorized" {
					return fail("NOT_LOGGED_IN")
				}
				return fail(api.Code)
			}
			checks["network"] = check{false, "检查服务地址和网络"}
			checks["identity"] = check{nil, "fixer login"}
			return fail("NETWORK_ERROR")
		}
		checks["network"], checks["identity"] = pass, pass
		kind := member.Kind
		if kind == "human" {
			kind = "user"
		}
		service, err := url.Parse(c.cfg.Server)
		if err != nil {
			return err
		}
		report["ok"], report["userId"], report["name"], report["organization"] = true, member.ID, member.Name, nil
		report["service"], report["identityType"], report["onBehalfOf"], report["expiresAt"] = service.Scheme+"://"+service.Host, kind, member.OwnerID, nil
		if !c.cfg.Expiry.IsZero() {
			report["expiresAt"] = c.cfg.Expiry
		}
		if a.jsonOut {
			return json.NewEncoder(a.out).Encode(report)
		}
		fmt.Fprintln(a.out, member.Name, kind)
		return nil
	}}
}

func (a *app) identity(c *client) error {
	member, raw, err := c.me()
	if err != nil {
		return err
	}
	a.emit(raw, func() {
		fmt.Fprintf(a.out, "%s (%s) %s\n", member.Name, member.Kind, c.cfg.Server)
		if member.Owner != "" {
			fmt.Fprintln(a.out, "归属人：", member.Owner)
		}
	})
	return nil
}

func (a *app) logoutCmd() *cobra.Command {
	return &cobra.Command{Use: "logout", Args: cobra.NoArgs, RunE: func(cmd *cobra.Command, args []string) error {
		cfg, err := loadClientConfig(a.configPath)
		if err != nil {
			return err
		}
		if cfg.Issuer != "" {
			_, err = a.device(cfg, "logout")
			return err
		}
		return os.Remove(a.configPath)
	}}
}

func (a *app) device(cfg clientConfig, action string) (string, error) {
	path, err := filepath.Abs(a.configPath)
	if err != nil {
		return "", err
	}
	if err = os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return "", err
	}
	lock := flock.New(path + ".lock")
	if err = lock.Lock(); err != nil {
		return "", err
	}
	defer lock.Unlock()
	var token oauth2.Token
	if action != "login" {
		cfg, err = loadClientConfig(path)
		if err != nil {
			return "", err
		}
		token = oauth2.Token{AccessToken: cfg.Token, RefreshToken: cfg.Refresh, Expiry: cfg.Expiry}
		if action == "access" && token.Valid() {
			return token.AccessToken, nil
		}
	}
	if !strings.HasPrefix(cfg.Issuer, "https://") || !strings.HasPrefix(cfg.Server, "https://") {
		return "", errors.New("HTTPS required")
	}
	httpClient := newHTTP()
	ctx := oidc.ClientContext(context.Background(), httpClient)
	provider, err := oidc.NewProvider(ctx, cfg.Issuer)
	if err != nil {
		return "", err
	}
	endpoint := provider.Endpoint()
	endpoint.AuthStyle = oauth2.AuthStyleInParams
	conf := oauth2.Config{ClientID: "fixer-cli", Endpoint: endpoint, Scopes: []string{"openid", "offline_access", "fixer"}}
	var next *oauth2.Token
	switch action {
	case "login":
		resource := oauth2.SetAuthURLParam("resource", cfg.Server)
		var grant *oauth2.DeviceAuthResponse
		grant, err = conf.DeviceAuth(ctx, resource)
		if err != nil {
			return "", deviceError(err)
		}
		fmt.Fprintln(os.Stderr, grant.VerificationURI, grant.UserCode)
		next, err = conf.DeviceAccessToken(ctx, grant, resource)
	case "logout":
		var metadata struct {
			Revocation string `json:"revocation_endpoint"`
		}
		if err = provider.Claims(&metadata); err != nil {
			return "", err
		}
		if !strings.HasPrefix(metadata.Revocation, "https://") {
			return "", errors.New("missing HTTPS revocation endpoint")
		}
		resp, err := httpClient.PostForm(metadata.Revocation, url.Values{"client_id": {conf.ClientID}, "token": {token.RefreshToken}, "token_type_hint": {"refresh_token"}})
		if err != nil {
			return "", err
		}
		defer resp.Body.Close()
		if resp.StatusCode != 200 {
			return "", errors.New(resp.Status)
		}
		return "", os.Remove(path)
	default:
		next, err = conf.TokenSource(ctx, &token).Token()
	}
	if err != nil {
		return "", deviceError(err)
	}
	if next.RefreshToken == "" {
		return "", errors.New("provider did not grant offline access")
	}
	var raw json.RawMessage
	if action == "login" {
		c := client{cfg: clientConfig{Server: cfg.Server, Token: next.AccessToken}, http: httpClient}
		raw, err = c.get("/api/me", nil, nil)
		if err != nil {
			return "", err
		}
	}
	cfg.Token, cfg.Refresh, cfg.Expiry = next.AccessToken, next.RefreshToken, next.Expiry
	if err = saveClientConfig(path, cfg); err != nil {
		return "", err
	}
	if action == "login" {
		a.emit(raw, func() { fmt.Fprintln(a.out, "已登录", cfg.Server) })
	}
	return next.AccessToken, nil
}

func deviceError(err error) error {
	var response *oauth2.RetrieveError
	if errors.As(err, &response) {
		return fmt.Errorf("%s: %s", response.Response.Status, response.ErrorCode)
	}
	return err
}
