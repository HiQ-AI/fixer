package cli

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/BurntSushi/toml"
)

type clientConfig struct {
	Refresh string    `toml:"refresh,omitempty"`
	Expiry  time.Time `toml:"expiry,omitempty"`
	Issuer  string    `toml:"issuer,omitempty"`
	Server  string    `toml:"server"`
	Token   string    `toml:"token"`
}

func defaultConfigPath() string {
	home, err := os.UserHomeDir()
	if err != nil {
		return filepath.Join(".config", "fixer", "config.toml")
	}
	return filepath.Join(home, ".config", "fixer", "config.toml")
}

func loadClientConfig(path string) (clientConfig, error) {
	var c clientConfig
	if _, err := toml.DecodeFile(path, &c); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return c, fmt.Errorf("还没有登录：先运行 fixer login <服务器地址> --token <令牌>（配置文件 %s 不存在）", path)
		}
		return c, err
	}
	if c.Server == "" || c.Token == "" {
		return c, fmt.Errorf("配置文件 %s 缺少 server 或 token", path)
	}
	return c, nil
}

func saveClientConfig(path string, c clientConfig) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	var buf bytes.Buffer
	if err := toml.NewEncoder(&buf).Encode(c); err != nil {
		return err
	}
	if path == defaultConfigPath() {
		if err := os.Chmod(filepath.Dir(path), 0700); err != nil {
			return err
		}
	}
	f, err := os.CreateTemp(filepath.Dir(path), ".fixer-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	if _, err = f.Write(buf.Bytes()); err != nil {
		f.Close()
		return err
	}
	if err = f.Close(); err != nil {
		return err
	}
	return os.Rename(f.Name(), path)
}

type client struct {
	cfg  clientConfig
	as   string
	http *http.Client
}

type apiError struct {
	Code    string `json:"error"`
	Message string `json:"message"`
}

func (e *apiError) Error() string { return e.Message }

func (c *client) do(method, path string, body any) (json.RawMessage, error) {
	var rd io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return nil, err
		}
		rd = bytes.NewReader(b)
	}
	req, err := http.NewRequest(method, strings.TrimRight(c.cfg.Server, "/")+path, rd)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+c.cfg.Token)
	req.Header.Set("User-Agent", "fixer-cli/"+version)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if c.as != "" {
		req.Header.Set("X-Fixer-As", c.as)
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode >= 300 {
		var e apiError
		if json.Unmarshal(raw, &e) == nil && e.Message != "" {
			return nil, &e
		}
		return nil, fmt.Errorf("%s %s: %s", method, path, resp.Status)
	}
	return raw, nil
}

func (c *client) get(path string, q url.Values, out any) (json.RawMessage, error) {
	if len(q) > 0 {
		path += "?" + q.Encode()
	}
	raw, err := c.do(http.MethodGet, path, nil)
	if err != nil || out == nil {
		return raw, err
	}
	return raw, json.Unmarshal(raw, out)
}

func (c *client) post(path string, body, out any) (json.RawMessage, error) {
	raw, err := c.do(http.MethodPost, path, body)
	if err != nil || out == nil || len(raw) == 0 {
		return raw, err
	}
	return raw, json.Unmarshal(raw, out)
}

func newHTTP() *http.Client { return &http.Client{Timeout: 30 * time.Second} }
