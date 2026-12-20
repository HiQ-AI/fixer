package server

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sync"
	"time"

	"github.com/HiQ-AI/fixer/internal/core"
)

type dingtalk struct {
	cfg  DingTalkConfig
	http *http.Client

	mu      sync.Mutex
	token   string
	expires time.Time
}

func newDingTalk(cfg DingTalkConfig, hc *http.Client) *dingtalk {
	return &dingtalk{cfg: cfg, http: hc}
}

func (d *dingtalk) do(ctx context.Context, method, endpoint string, header map[string]string, body, out any) error {
	var rd io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return err
		}
		rd = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, endpoint, rd)
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	for k, v := range header {
		req.Header.Set(k, v)
	}
	resp, err := d.http.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		return err
	}
	if resp.StatusCode >= 300 {
		return fmt.Errorf("dingtalk %s: %s: %s", redact(endpoint), resp.Status, raw)
	}
	var probe struct {
		ErrCode *int   `json:"errcode"`
		ErrMsg  string `json:"errmsg"`
	}
	if err := json.Unmarshal(raw, &probe); err != nil {
		return fmt.Errorf("dingtalk %s: %w", redact(endpoint), err)
	}
	if probe.ErrCode != nil && *probe.ErrCode != 0 {
		return fmt.Errorf("dingtalk %s: errcode %d: %s", redact(endpoint), *probe.ErrCode, probe.ErrMsg)
	}
	return json.Unmarshal(raw, out)
}

func redact(endpoint string) string {
	u, err := url.Parse(endpoint)
	if err != nil {
		return endpoint
	}
	u.RawQuery = ""
	return u.String()
}

func (d *dingtalk) appToken(ctx context.Context) (string, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.token != "" && time.Now().Before(d.expires) {
		return d.token, nil
	}
	var out struct {
		AccessToken string `json:"accessToken"`
		ExpireIn    int64  `json:"expireIn"`
	}
	err := d.do(ctx, http.MethodPost, "https://api.dingtalk.com/v1.0/oauth2/accessToken", nil,
		map[string]string{"appKey": d.cfg.ClientID, "appSecret": d.cfg.ClientSecret}, &out)
	if err != nil {
		return "", err
	}
	d.token = out.AccessToken
	d.expires = time.Now().Add(time.Duration(out.ExpireIn)*time.Second - 5*time.Minute)
	return d.token, nil
}

func (d *dingtalk) oapi(ctx context.Context, path string, body, out any) error {
	tok, err := d.appToken(ctx)
	if err != nil {
		return err
	}
	return d.do(ctx, http.MethodPost, "https://oapi.dingtalk.com"+path+"?access_token="+url.QueryEscape(tok), nil, body, out)
}

func (d *dingtalk) authURL(redirect, state string) string {
	q := url.Values{}
	q.Set("redirect_uri", redirect)
	q.Set("response_type", "code")
	q.Set("client_id", d.cfg.ClientID)
	q.Set("scope", "openid")
	q.Set("state", state)
	q.Set("prompt", "consent")
	return "https://login.dingtalk.com/oauth2/auth?" + q.Encode()
}

func (d *dingtalk) loginByOAuth(ctx context.Context, code string) (core.Identity, error) {
	var tok struct {
		AccessToken string `json:"accessToken"`
	}
	err := d.do(ctx, http.MethodPost, "https://api.dingtalk.com/v1.0/oauth2/userAccessToken", nil, map[string]string{
		"clientId": d.cfg.ClientID, "clientSecret": d.cfg.ClientSecret, "code": code, "grantType": "authorization_code",
	}, &tok)
	if err != nil {
		return core.Identity{}, err
	}
	var me struct {
		Nick    string `json:"nick"`
		UnionID string `json:"unionId"`
		Email   string `json:"email"`
	}
	if err := d.do(ctx, http.MethodGet, "https://api.dingtalk.com/v1.0/contact/users/me", map[string]string{"x-acs-dingtalk-access-token": tok.AccessToken}, nil, &me); err != nil {
		return core.Identity{}, err
	}
	var byUnion struct {
		Result struct {
			UserID string `json:"userid"`
		} `json:"result"`
	}
	if err := d.oapi(ctx, "/topapi/user/getbyunionid", map[string]string{"unionid": me.UnionID}, &byUnion); err != nil {
		return core.Identity{}, err
	}
	return core.Identity{Provider: "dingtalk", Subject: byUnion.Result.UserID, Name: me.Nick, Email: me.Email}, nil
}

func (d *dingtalk) loginInApp(ctx context.Context, code string) (core.Identity, error) {
	var out struct {
		Result struct {
			UserID string `json:"userid"`
			Name   string `json:"name"`
		} `json:"result"`
	}
	if err := d.oapi(ctx, "/topapi/v2/user/getuserinfo", map[string]string{"code": code}, &out); err != nil {
		return core.Identity{}, err
	}
	return core.Identity{Provider: "dingtalk", Subject: out.Result.UserID, Name: out.Result.Name}, nil
}

type orgDepartment struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
}

func (d *dingtalk) department(ctx context.Context, dept int64) ([]orgDepartment, []core.OrgUser, error) {
	var sub struct {
		Result []struct {
			DeptID int64  `json:"dept_id"`
			Name   string `json:"name"`
		} `json:"result"`
	}
	if err := d.oapi(ctx, "/topapi/v2/department/listsub", map[string]any{"dept_id": dept}, &sub); err != nil {
		return nil, nil, err
	}
	depts := []orgDepartment{}
	for _, s := range sub.Result {
		depts = append(depts, orgDepartment{ID: s.DeptID, Name: s.Name})
	}
	users := []core.OrgUser{}
	cursor := int64(0)
	for {
		var page struct {
			Result struct {
				HasMore    bool  `json:"has_more"`
				NextCursor int64 `json:"next_cursor"`
				List       []struct {
					UserID string `json:"userid"`
					Name   string `json:"name"`
				} `json:"list"`
			} `json:"result"`
		}
		if err := d.oapi(ctx, "/topapi/user/listsimple", map[string]any{"dept_id": dept, "cursor": cursor, "size": 100}, &page); err != nil {
			return nil, nil, err
		}
		for _, u := range page.Result.List {
			users = append(users, core.OrgUser{UserID: u.UserID, Name: u.Name})
		}
		if !page.Result.HasMore {
			return depts, users, nil
		}
		cursor = page.Result.NextCursor
	}
}

func (d *dingtalk) orgUsers(ctx context.Context, roots []int64) ([]core.OrgUser, error) {
	depts := append([]int64{}, roots...)
	seenDept := map[int64]bool{}
	seen := map[string]bool{}
	var users []core.OrgUser
	for len(depts) > 0 {
		dept := depts[0]
		depts = depts[1:]
		if seenDept[dept] {
			continue
		}
		seenDept[dept] = true
		sub, list, err := d.department(ctx, dept)
		if err != nil {
			return nil, err
		}
		for _, s := range sub {
			depts = append(depts, s.ID)
		}
		for _, u := range list {
			if !seen[u.UserID] {
				seen[u.UserID] = true
				users = append(users, u)
			}
		}
	}
	return users, nil
}

func (d *dingtalk) user(ctx context.Context, userID string) (core.OrgUser, error) {
	var out struct {
		Result struct {
			UserID string `json:"userid"`
			Name   string `json:"name"`
			Email  string `json:"email"`
			Avatar string `json:"avatar"`
		} `json:"result"`
	}
	if err := d.oapi(ctx, "/topapi/v2/user/get", map[string]string{"userid": userID}, &out); err != nil {
		return core.OrgUser{}, err
	}
	return core.OrgUser{UserID: out.Result.UserID, Name: out.Result.Name, Email: out.Result.Email, Avatar: out.Result.Avatar}, nil
}

func (d *dingtalk) workNotice(ctx context.Context, userID, title, markdown, link string) error {
	var out struct {
		TaskID int64 `json:"task_id"`
	}
	return d.oapi(ctx, "/topapi/message/corpconversation/asyncsend_v2", map[string]any{
		"agent_id":    d.cfg.AgentID,
		"userid_list": userID,
		"msg": map[string]any{
			"msgtype": "action_card",
			"action_card": map[string]string{
				"title":        title,
				"markdown":     markdown,
				"single_title": "打开",
				"single_url":   link,
			},
		},
	}, &out)
}
