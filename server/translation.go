package main

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

const maxUpload = 20 << 20

var errImage = errors.New("invalid image")

func readImage(r *http.Request) ([]byte, string, error) {
	media, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
	switch media {
	case "application/json":
		var in struct {
			Image string `json:"image_base64"`
			Lang  string `json:"target_lang"`
		}
		body, err := io.ReadAll(r.Body)
		if err != nil {
			return nil, "", err
		}
		if json.Unmarshal(body, &in) != nil {
			return nil, "", errImage
		}
		data := strings.TrimSpace(in.Image)
		if strings.HasPrefix(data, "data:image/") {
			prefix, raw, ok := strings.Cut(data, ",")
			if !ok || !strings.HasSuffix(prefix, ";base64") {
				return nil, "", errImage
			}
			data = raw
		}
		enc := base64.StdEncoding
		if len(data)%4 != 0 {
			enc = base64.RawStdEncoding
		}
		image, err := enc.DecodeString(data)
		return image, in.Lang, err

	case "multipart/form-data":
		// ParseMultipartForm and FormFile may spool files to disk. Stream parts directly.
		reader, err := r.MultipartReader()
		if err != nil {
			return nil, "", err
		}
		var image []byte
		var lang string
		for {
			part, err := reader.NextPart()
			if err == io.EOF {
				break
			}
			if err != nil {
				return nil, "", err
			}
			switch part.FormName() {
			case "image":
				image, err = io.ReadAll(part)
			case "target_lang":
				var raw []byte
				raw, err = io.ReadAll(part)
				lang = string(raw)
			}
			if err != nil {
				return nil, "", err
			}
		}
		_, err = io.Copy(io.Discard, r.Body)
		return image, lang, err
	default:
		return nil, "", errImage
	}
}

func (a *api) translate(w http.ResponseWriter, r *http.Request, user Account) {
	if r.ContentLength > maxUpload {
		failCode(w, 413, "PAYLOAD_TOO_LARGE", "请求体不能超过 20 MB")
		return
	}
	select {
	case a.uploads <- struct{}{}:
		defer func() { <-a.uploads }()
	case <-r.Context().Done():
		failCode(w, 429, "TRANSLATE_RATE_LIMITED", "翻译请求过于频繁，请稍后重试")
		return
	case <-time.After(150 * time.Millisecond):
		failCode(w, 429, "TRANSLATE_RATE_LIMITED", "翻译请求过于频繁，请稍后重试")
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxUpload)
	image, lang, err := readImage(r)
	var tooLarge *http.MaxBytesError
	if errors.As(err, &tooLarge) {
		failCode(w, 413, "PAYLOAD_TOO_LARGE", "请求体不能超过 20 MB")
		return
	}
	if err != nil {
		failCode(w, 400, "INVALID_IMAGE", "图片数据无效")
		return
	}
	mimeType := http.DetectContentType(image)
	switch mimeType {
	case "image/jpeg", "image/png", "image/webp", "image/gif":
	default:
		failCode(w, 400, "UNSUPPORTED_IMAGE", "仅支持 JPEG、PNG、WebP 或 GIF 图片")
		return
	}
	lang = strings.TrimSpace(lang)
	if lang == "" {
		lang = "简体中文"
	}
	if !utf8.ValidString(lang) || utf8.RuneCountInString(lang) > 64 {
		failCode(w, 400, "INVALID_TARGET_LANG", "目标语言无效")
		return
	}
	key, err := a.store.APIKey(r.Context())
	if err != nil {
		internalError(w)
		return
	}
	if strings.TrimSpace(key) == "" {
		respond(w, 503, object{"code": "API_KEY_UNSET", "error": "服务端尚未配置 API Key", "detail": "请管理员在 Web 控制台填写 DeepSeek API Key 后重试。"})
		return
	}
	start := time.Now()
	dataURL := "data:" + mimeType + ";base64," + base64.StdEncoding.EncodeToString(image)
	// Uploads can take long enough for an administrator to revoke the session.
	if _, ok := a.currentAccount(w, r, user.ID, user.TokenVersion); !ok {
		return
	}
	res := a.chat(r.Context(), key, translationRequest(lang, dataURL), 60*time.Second)
	if res.invalidKey() {
		respond(w, 502, object{"code": "UPSTREAM_INVALID_KEY", "error": "上游返回 " + strconv.Itoa(res.status) + " " + http.StatusText(res.status), "detail": "DeepSeek API Key 无效，请在控制台更换。"})
		return
	}
	if res.problem != "" {
		respond(w, 502, object{"code": "UPSTREAM_FAILED", "error": "翻译服务调用失败", "detail": res.problem})
		return
	}
	result, ok := parseSelection(res.body)
	// A misbehaving upstream can echo the image in a text field.
	_, encoded, _ := strings.Cut(dataURL, ",")
	if !ok || strings.Contains(result.Source, encoded) || strings.Contains(result.Translated, encoded) {
		respond(w, 502, object{"code": "UPSTREAM_BAD_FORMAT", "error": "翻译服务调用失败", "detail": "上游响应格式无效"})
		return
	}
	if result.NoText {
		respond(w, 422, object{"code": "NO_TEXT", "error": "圈内没有识别到文字", "detail": "试着把整行文字完整地圈起来，笔迹闭合效果最好。"})
		return
	}
	record, err := a.store.SaveTranslation(r.Context(), user.ID, Translation{
		TargetLang: lang, SourceText: result.Source, TranslatedText: result.Translated,
	})
	if errors.Is(err, errNotFound) {
		userDeleted(w)
		return
	}
	if err != nil {
		internalError(w)
		return
	}
	respond(w, 200, struct {
		Translation
		Elapsed int64 `json:"elapsed_ms"`
	}{record, time.Since(start).Milliseconds()})
}

func (a *api) history(w http.ResponseWriter, r *http.Request, user Account) {
	limit := 200
	if raw := r.URL.Query().Get("limit"); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil || n <= 0 {
			failCode(w, 400, "INVALID_QUERY", "limit 无效")
			return
		}
		limit = min(n, 200)
	}
	var beforeID int64
	if raw := r.URL.Query().Get("before_id"); raw != "" {
		id, err := strconv.ParseInt(raw, 10, 64)
		if err != nil || id <= 0 {
			failCode(w, 400, "INVALID_QUERY", "before_id 无效")
			return
		}
		beforeID = id
	}
	items, err := a.store.History(r.Context(), user.ID, beforeID, limit)
	if err != nil {
		internalError(w)
		return
	}
	respond(w, 200, object{"items": items})
}

func (a *api) deleteTranslation(w http.ResponseWriter, r *http.Request, user Account) {
	writeChange(w, a.store.DeleteTranslation(r.Context(), user.ID, pathID(r)), "RECORD_NOT_FOUND", "记录不存在")
}
