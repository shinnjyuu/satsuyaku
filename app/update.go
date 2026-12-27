package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"golang.org/x/mod/semver"
)

const repo = "shinnjyuu/satsuyaku"

const maxAPKBytes = 128 << 20

var errAPKSize = errors.New("安装包超过 128 MiB")

func updateDir() string { return filepath.Join(os.TempDir(), "satsuyaku-updates") }

func cleanUpdates(dir string) {
	entries, _ := os.ReadDir(dir)
	for _, entry := range entries {
		if entry.Type().IsRegular() && (filepath.Ext(entry.Name()) == ".apk" || filepath.Ext(entry.Name()) == ".part") {
			_ = os.Remove(filepath.Join(dir, entry.Name()))
		}
	}
}

type updater struct {
	baseURL string
	client  *http.Client
}

func githubUpdater() updater {
	return updater{"https://api.github.com/repos/" + repo, &http.Client{Timeout: 10 * time.Minute}}
}

type asset struct {
	Name string `json:"name"`
	URL  string `json:"browser_download_url"`
	Size int64  `json:"size"`
}

type release struct {
	Tag       string    `json:"tag_name"`
	Published time.Time `json:"published_at"`
	Body      string    `json:"body"`
	Assets    []asset   `json:"assets"`
	apk, sums asset
}

func versionTag(v string) string { return "v" + strings.TrimPrefix(strings.TrimSpace(v), "v") }
func newer(tag, installed string) bool {
	a, b := versionTag(tag), versionTag(installed)
	return semver.IsValid(a) && semver.IsValid(b) && semver.Compare(a, b) > 0
}

func (r *release) notes() []string {
	var notes []string
	for line := range strings.SplitSeq(r.Body, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		notes = append(notes, strings.TrimLeft(line, "-*+• "))
	}
	return notes
}

func localMock(u *url.URL) bool {
	return u != nil && u.Scheme == "http" && (u.Hostname() == "localhost" || u.Hostname() == "127.0.0.1")
}

// A test server may use loopback HTTP. The production GitHub client
// requires HTTPS for the API, checksums, APK, and every redirect hop.
func (u updater) validateURL(target *url.URL) error {
	base, _ := url.Parse(u.baseURL)
	if target == nil || target.Hostname() == "" || target.User != nil ||
		(target.Scheme != "https" && !(localMock(base) && localMock(target))) {
		return errors.New("更新地址必须使用 HTTPS")
	}
	return nil
}

func (u updater) get(ctx context.Context, address string) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return nil, err
	}
	if err = u.validateURL(req.URL); err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "satsuyaku/"+Version)
	client := *u.client
	client.CheckRedirect = func(next *http.Request, via []*http.Request) error {
		if len(via) >= 10 {
			return errors.New("更新请求重定向过多")
		}
		if err := u.validateURL(next.URL); err != nil {
			return err
		}
		if u.client.CheckRedirect != nil {
			return u.client.CheckRedirect(next, via)
		}
		return nil
	}
	return client.Do(req)
}

// Match complete name components so an unrelated APK cannot win by order.
func apkPriority(name string) int {
	name = strings.ToLower(name)
	if !strings.HasSuffix(name, ".apk") || strings.ContainsAny(name, "/\\") {
		return 0
	}
	parts := strings.FieldsFunc(strings.TrimSuffix(name, ".apk"), func(r rune) bool { return r == '-' || r == '_' || r == '.' })
	if len(parts) == 0 || parts[0] != "satsuyaku" {
		return 0
	}
	if slices.Contains(parts, "arm64") {
		return 2
	}
	if slices.Contains(parts, "universal") {
		return 1
	}
	return 0
}

func (u updater) latest(ctx context.Context, installed string) (*release, error) {
	res, err := u.get(ctx, strings.TrimSuffix(u.baseURL, "/")+"/releases/latest")
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	if res.StatusCode == 404 {
		return nil, nil
	}
	if res.StatusCode != 200 {
		return nil, fmt.Errorf("GitHub · %s", res.Status)
	}
	var r release
	if err = json.NewDecoder(io.LimitReader(res.Body, 2<<20)).Decode(&r); err != nil {
		return nil, err
	}
	if !semver.IsValid(versionTag(r.Tag)) {
		return nil, errors.New("发布版本号无效")
	}
	if !newer(r.Tag, installed) {
		return nil, nil
	}
	for _, a := range r.Assets {
		n := strings.ToLower(a.Name)
		if n == "sha256sums" {
			r.sums = a
		}
		if a.URL != "" && apkPriority(n) > apkPriority(r.apk.Name) {
			r.apk = a
		}
	}
	if r.apk.URL == "" {
		return nil, errors.New("新版本未提供适用的 arm64 或通用 APK")
	}
	if r.apk.Size > maxAPKBytes {
		return nil, errAPKSize
	}
	for _, file := range []asset{r.apk, r.sums} {
		if file.Name != "" {
			target, err := url.Parse(file.URL)
			if err != nil {
				return nil, err
			}
			if err = u.validateURL(target); err != nil {
				return nil, err
			}
		}
	}
	return &r, nil
}

func checksum(data []byte, name string) (string, error) {
	for line := range strings.SplitSeq(string(data), "\n") {
		f := strings.Fields(line)
		if len(f) != 2 || strings.TrimPrefix(strings.TrimPrefix(f[1], "*"), "./") != name {
			continue
		}
		if b, err := hex.DecodeString(f[0]); err == nil && len(b) == sha256.Size {
			return strings.ToLower(f[0]), nil
		}
	}
	return "", errors.New("SHA256SUMS 缺少有效的安装包校验值")
}

func (u updater) expectedHash(ctx context.Context, r *release) (string, error) {
	if r.sums.Name == "" {
		return "", nil
	}
	res, err := u.get(ctx, r.sums.URL)
	if err != nil {
		return "", err
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		return "", fmt.Errorf("SHA256SUMS · %s", res.Status)
	}
	data, err := io.ReadAll(io.LimitReader(res.Body, 1<<20))
	if err != nil {
		return "", err
	}
	return checksum(data, r.apk.Name)
}

// Stage beside the final file. Never hand the installer partial or unverified bytes.
func (u updater) download(ctx context.Context, r *release, dest string, progress func(int64, int64)) error {
	if r.apk.Size > maxAPKBytes {
		return errAPKSize
	}
	if apkPriority(r.apk.Name) == 0 {
		return errors.New("安装包不适用于此设备")
	}
	want, err := u.expectedHash(ctx, r)
	if err != nil {
		return err
	}
	res, err := u.get(ctx, r.apk.URL)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		return fmt.Errorf("APK · %s", res.Status)
	}
	if res.ContentLength > maxAPKBytes {
		return errAPKSize
	}
	total := r.apk.Size
	if total <= 0 {
		total = res.ContentLength
	}
	if err = os.MkdirAll(filepath.Dir(dest), 0700); err != nil {
		return err
	}
	f, err := os.CreateTemp(filepath.Dir(dest), "satsuyaku-*.part")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	defer f.Close()
	hash := sha256.New()
	writer := io.MultiWriter(f, hash)
	var done, last int64
	buf := make([]byte, 64<<10)
	body := io.LimitReader(res.Body, maxAPKBytes+1)
	for {
		n, e := body.Read(buf)
		if done+int64(n) > maxAPKBytes {
			return errAPKSize
		}
		if n > 0 {
			if _, err = writer.Write(buf[:n]); err != nil {
				return err
			}
			done += int64(n)
			if done-last >= 128<<10 {
				progress(done, total)
				last = done
			}
		}
		if e == io.EOF {
			break
		}
		if e != nil {
			return e
		}
	}
	if done == 0 || total > 0 && done != total {
		return errors.New("安装包下载不完整")
	}
	if want != "" && hex.EncodeToString(hash.Sum(nil)) != want {
		return errors.New("安装包 SHA-256 校验失败")
	}
	if err = f.Close(); err != nil {
		return err
	}
	if err = ctx.Err(); err != nil {
		return err
	}
	if err = os.Rename(f.Name(), dest); err != nil {
		return err
	}
	progress(done, done)
	return nil
}
