package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

var (
	errServerURL    = errors.New("服务器地址需以 https:// 开头")
	errMissingToken = errors.New("服务器未返回登录令牌")
	errDelete       = errors.New("删除失败")
)

type account struct {
	ID       int64  `json:"id"`
	Username string `json:"username"`
}

type translation struct {
	ID         int64  `json:"id"`
	Target     string `json:"target_lang"`
	Source     string `json:"source_text"`
	Translated string `json:"translated_text"`
	Created    int64  `json:"created_at"` // Unix milliseconds
	Elapsed    int64  `json:"elapsed_ms"`
}

type apiError struct {
	Status  int    `json:"-"`
	Code    string `json:"code"`
	Message string `json:"error"`
	Detail  string `json:"detail"`
}

func (e *apiError) Error() string { return e.Message }

type api struct{ server, token string }

func serverURL(raw string) (string, error) {
	raw = strings.TrimRight(strings.TrimSpace(raw), "/")
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
		return "", errServerURL
	}
	return raw, nil
}

var instanceClient = &http.Client{Timeout: 75 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}

func (c api) request(ctx context.Context, method, path string, body, out any) error {
	var buf bytes.Buffer
	if body != nil {
		if err := json.NewEncoder(&buf).Encode(body); err != nil {
			return err
		}
	}
	req, err := http.NewRequestWithContext(ctx, method, c.server+"/api/"+path, &buf)
	if err != nil {
		return err
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if c.token != "" {
		req.Header.Set("Authorization", "Bearer "+c.token)
	}
	res, err := instanceClient.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	dec := json.NewDecoder(io.LimitReader(res.Body, 16<<20))
	if res.StatusCode != http.StatusOK {
		e := &apiError{Status: res.StatusCode}
		_ = dec.Decode(e)
		if e.Message == "" {
			e.Message = res.Status
		}
		return e
	}
	return dec.Decode(out)
}

func (c api) login(ctx context.Context, name, password string) (string, account, error) {
	var r struct {
		Token string  `json:"token"`
		User  account `json:"user"`
	}
	err := c.request(ctx, "POST", "auth/login", map[string]string{"username": name, "password": password}, &r)
	if err == nil && r.Token == "" {
		err = errMissingToken
	}
	return r.Token, r.User, err
}

func (c api) me(ctx context.Context) (account, error) {
	var user account
	err := c.request(ctx, "GET", "auth/me", nil, &user)
	return user, err
}

func (c api) translate(ctx context.Context, jpeg []byte, lang string) (translation, error) {
	var t translation
	// encoding/json encodes []byte directly as padded standard base64.
	err := c.request(ctx, "POST", "translate", struct {
		Image  []byte `json:"image_base64"`
		Target string `json:"target_lang"`
	}{jpeg, lang}, &t)
	return t, err
}

func (c api) history(ctx context.Context) ([]translation, error) {
	var r struct {
		Items []translation `json:"items"`
	}
	err := c.request(ctx, "GET", "translations", nil, &r)
	return r.Items, err
}

func (c api) delete(ctx context.Context, id int64) error {
	var r struct {
		OK bool `json:"ok"`
	}
	if err := c.request(ctx, "DELETE", fmt.Sprintf("translations/%d", id), nil, &r); err != nil {
		return err
	}
	if !r.OK {
		return errDelete
	}
	return nil
}
