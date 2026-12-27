package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"html"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"golang.org/x/mod/semver"
)

var (
	errAPKSize         = errors.New("安装包超过 128 MiB")
	errUpdateHTTPS     = errors.New("更新地址必须使用 HTTPS")
	errUpdateRedirects = errors.New("更新请求重定向过多")
	errReleaseVersion  = errors.New("发布版本号无效")
	errMissingAPK      = errors.New("新版本未提供适用的 arm64 或通用 APK")
	errMissingChecksum = errors.New("SHA256SUMS 缺少有效的安装包校验值")
	errIncompatibleAPK = errors.New("安装包不适用于此设备")
	errIncompleteAPK   = errors.New("安装包下载不完整")
	errAPKChecksum     = errors.New("安装包 SHA-256 校验失败")
)

const repo = "shinnjyuu/satsuyaku"

const maxAPKBytes = 128 << 20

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
	webURL  string
	client  *http.Client
}

func githubUpdater() updater {
	return updater{
		webURL: "https://github.com/" + repo,
		client: &http.Client{Timeout: 10 * time.Minute},
	}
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
	web, _ := url.Parse(u.webURL)
	if target == nil || target.Hostname() == "" || target.User != nil ||
		(target.Scheme != "https" && !(localMock(target) && (localMock(base) || localMock(web)))) {
		return errUpdateHTTPS
	}
	return nil
}

func (u updater) get(ctx context.Context, address string) (*http.Response, error) {
	return u.request(ctx, http.MethodGet, address, false)
}

func (u updater) request(ctx context.Context, method, address string, stopAtTag bool) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, method, address, nil)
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
			return errUpdateRedirects
		}
		if err := u.validateURL(next.URL); err != nil {
			return err
		}
		if stopAtTag && strings.Contains(next.URL.Path, "/releases/tag/") {
			return http.ErrUseLastResponse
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
	if u.baseURL == "" && u.webURL != "" {
		return u.latestWeb(ctx, installed)
	}
	res, err := u.get(ctx, strings.TrimSuffix(u.baseURL, "/")+"/releases/latest")
	if u.webURL != "" && ((err != nil && ctx.Err() == nil) ||
		(res != nil && (res.StatusCode == http.StatusForbidden || res.StatusCode == http.StatusTooManyRequests || res.StatusCode >= 500))) {
		if res != nil && res.Body != nil {
			res.Body.Close()
		}
		return u.latestWeb(ctx, installed)
	}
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
		return nil, errReleaseVersion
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
	if err := u.validateAssets(&r); err != nil {
		return nil, err
	}
	return &r, nil
}

func (u updater) latestWeb(ctx context.Context, installed string) (*release, error) {
	webBase := strings.TrimSuffix(u.webURL, "/")
	tag, err := u.latestTag(ctx, webBase+"/releases/latest")
	if err != nil || !newer(tag, installed) {
		return nil, err
	}
	r := &release{Tag: tag}
	dlBase := webBase + "/releases/download/" + url.PathEscape(tag)
	if err := u.webAssets(ctx, dlBase, r); err != nil {
		return nil, err
	}
	if err := u.validateAssets(r); err != nil {
		return nil, err
	}
	u.loadNotes(ctx, webBase+"/releases.atom", r)
	return r, nil
}

// Stop at the tag redirect so an up-to-date client never loads the release page.
func (u updater) latestTag(ctx context.Context, address string) (string, error) {
	res, err := u.request(ctx, http.MethodGet, address, true)
	if err != nil {
		return "", err
	}
	defer res.Body.Close()
	if res.StatusCode == http.StatusNotFound {
		return "", nil
	}
	if res.StatusCode >= 400 {
		return "", fmt.Errorf("GitHub · %s", res.Status)
	}
	target := res.Request.URL
	if res.StatusCode >= 300 && res.Header.Get("Location") != "" {
		target, err = res.Location()
		if err != nil {
			return "", err
		}
		if err := u.validateURL(target); err != nil {
			return "", err
		}
	}
	_, rawTag, ok := strings.Cut(target.EscapedPath(), "/releases/tag/")
	if !ok {
		return "", nil
	}
	tag, err := url.PathUnescape(strings.TrimRight(rawTag, "/"))
	if err != nil || strings.Contains(tag, "/") || !semver.IsValid(versionTag(tag)) {
		return "", errReleaseVersion
	}
	return tag, nil
}

func (u updater) webAssets(ctx context.Context, dlBase string, r *release) error {
	sumsURL := dlBase + "/SHA256SUMS"
	res, err := u.get(ctx, sumsURL)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	switch res.StatusCode {
	case http.StatusOK:
		data, err := io.ReadAll(io.LimitReader(res.Body, 1<<20))
		if err != nil {
			return err
		}
		r.sums = asset{Name: "SHA256SUMS", URL: sumsURL}
		best := 0
		for line := range strings.SplitSeq(string(data), "\n") {
			name, _ := checksumLine(line)
			if priority := apkPriority(name); priority > best {
				best = priority
				r.apk = asset{Name: name, URL: dlBase + "/" + url.PathEscape(name)}
			}
		}
	case http.StatusNotFound:
		name := "satsuyaku-" + r.Tag + "-android-arm64.apk"
		apkURL := dlBase + "/" + url.PathEscape(name)
		probe, err := u.request(ctx, http.MethodHead, apkURL, false)
		if err != nil {
			return err
		}
		defer probe.Body.Close()
		if probe.StatusCode == http.StatusOK {
			r.apk = asset{Name: name, URL: apkURL, Size: max(0, probe.ContentLength)}
		} else if probe.StatusCode != http.StatusNotFound {
			return fmt.Errorf("APK · %s", probe.Status)
		}
	default:
		return fmt.Errorf("SHA256SUMS · %s", res.Status)
	}
	return nil
}

var noteBreaks = strings.NewReplacer("<li>", "- ", "</li>", "\n", "</p>", "\n",
	"</h1>", "\n", "</h2>", "\n", "</h3>", "\n",
	"<br>", "\n", "<br/>", "\n", "<br />", "\n")
var noteTags = regexp.MustCompile(`<[^>]*>`)

// Feed metadata is optional and must never prevent installation.
func (u updater) loadNotes(ctx context.Context, address string, r *release) {
	res, err := u.get(ctx, address)
	if err != nil {
		return
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return
	}
	var feed struct {
		Entries []struct {
			Title   string `xml:"title"`
			Updated string `xml:"updated"`
			Link    struct {
				Href string `xml:"href,attr"`
			} `xml:"link"`
			Content string `xml:"content"`
		} `xml:"entry"`
	}
	if err := xml.NewDecoder(io.LimitReader(res.Body, 2<<20)).Decode(&feed); err != nil {
		return
	}
	for _, entry := range feed.Entries {
		if strings.HasSuffix(entry.Link.Href, "/releases/tag/"+r.Tag) || strings.TrimSpace(entry.Title) == r.Tag {
			r.Published, _ = time.Parse(time.RFC3339, entry.Updated)
			r.Body = html.UnescapeString(noteTags.ReplaceAllString(noteBreaks.Replace(entry.Content), ""))
			return
		}
	}
}

func (u updater) validateAssets(r *release) error {
	if r.apk.URL == "" {
		return errMissingAPK
	}
	if r.apk.Size > maxAPKBytes {
		return errAPKSize
	}
	for _, file := range []asset{r.apk, r.sums} {
		if file.Name != "" {
			target, err := url.Parse(file.URL)
			if err != nil {
				return err
			}
			if err = u.validateURL(target); err != nil {
				return err
			}
		}
	}
	return nil
}

func checksumLine(line string) (name, hash string) {
	f := strings.Fields(line)
	if len(f) != 2 || len(f[0]) != 2*sha256.Size {
		return "", ""
	}
	name = strings.TrimPrefix(strings.TrimPrefix(f[1], "*"), "./")
	if _, err := hex.DecodeString(f[0]); err != nil || strings.ContainsAny(name, "/\\") {
		return "", ""
	}
	return name, strings.ToLower(f[0])
}

func checksum(data []byte, name string) (string, error) {
	for line := range strings.SplitSeq(string(data), "\n") {
		if file, hash := checksumLine(line); file == name && hash != "" {
			return hash, nil
		}
	}
	return "", errMissingChecksum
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
		return errIncompatibleAPK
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
		return errIncompleteAPK
	}
	if want != "" && hex.EncodeToString(hash.Sum(nil)) != want {
		return errAPKChecksum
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
