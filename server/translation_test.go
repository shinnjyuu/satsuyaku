package main

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

const png = "iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mP8/x8AAwMCAO+/lZsAAAAASUVORK5CYII="

func mockDeepSeek(t *testing.T) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "POST" || r.URL.Path != "/chat/completions" || r.Header.Get("Content-Type") != "application/json" {
			t.Errorf("unexpected upstream request %s %s", r.Method, r.URL)
		}
		key, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
		if !ok || key == "" {
			t.Error("no Bearer key")
		}
		var in struct {
			Model       string
			Temperature float64
			Thinking    struct{ Type string } `json:"thinking"`
			Format      struct{ Type string } `json:"response_format"`
			MaxTokens   int                   `json:"max_tokens"`
			Messages    []struct {
				Role    string
				Content json.RawMessage
			}
		}
		if err := json.NewDecoder(r.Body).Decode(&in); err != nil || in.Model != "deepseek-flash" {
			t.Error("invalid chat body", err)
		}
		if in.Thinking.Type != "disabled" {
			t.Errorf("thinking mode = %q, want disabled", in.Thinking.Type)
		}
		if in.MaxTokens != 0 {
			if in.MaxTokens != 4 || len(in.Messages) != 1 || in.Messages[0].Role != "user" || string(in.Messages[0].Content) != `"ping"` {
				t.Error("invalid probe request")
			}
			if key != "sk-test-secret-3f9a" && key != "unauthorized" && key != "forbidden" {
				t.Error("unexpected probe key")
			}
		} else {
			var prompt string
			var parts []struct {
				Type, Text string
				Image      struct{ URL string } `json:"image_url"`
			}
			if in.Temperature != 0.1 || in.Format.Type != "json_object" || len(in.Messages) != 2 ||
				in.Messages[0].Role != "system" || json.Unmarshal(in.Messages[0].Content, &prompt) != nil || prompt != systemPrompt ||
				in.Messages[1].Role != "user" || json.Unmarshal(in.Messages[1].Content, &parts) != nil || len(parts) != 2 ||
				parts[0].Type != "text" || parts[1].Type != "image_url" || parts[1].Image.URL != "data:image/png;base64,"+png {
				t.Error("invalid VLM request")
			} else {
				lang := "简体中文"
				if key == "english" {
					lang = "English"
				}
				if parts[0].Text != "请将图中手绘圈出区域内的文字翻译为："+lang+"。无需输出解释，仅返回 JSON。" {
					t.Errorf("prompt: %q", parts[0].Text)
				}
			}
		}
		content := `{"source_text":"お茶","translated_text":"茶","no_text":false}`
		switch key {
		case "unauthorized":
			w.WriteHeader(401)
			return
		case "forbidden":
			w.WriteHeader(403)
			return
		case "limited":
			respond(w, 429, object{"error": object{"message": "try later"}})
			return
		case "english":
			content = `{"source_text":"お茶","translated_text":"Tea"}`
		case "missing":
			content = `{"source_text":"茶"}`
		case "whitespace":
			content = `{"source_text":"茶","translated_text":" "}`
		case "empty":
			content = `{"source_text":"茶","no_text":true}`
		case "blank":
			content = `{"source_text":"  "}`
		case "broken":
			content = "not json"
		case "echo":
			content = `{"source_text":"data:image/png;base64,` + png + `","translated_text":"茶"}`
		}
		respond(w, 200, object{"choices": []object{{"message": object{"content": content}}}})
	}
}

func TestTranslationAndHistory(t *testing.T) {
	f := setup(t)
	admin := f.admin()
	user := f.create(admin, "user_1")
	other := f.create(admin, "user_2")
	f.call("PUT", "admin/deepseek-key", admin, keyInput{"valid"}, 200)
	result := f.call("POST", "translate", user, object{
		"image_base64": "data:image/jpeg;base64," + png, "target_lang": "  ",
	}, 200)
	if result["id"] != 1.0 || result["target_lang"] != "简体中文" || result["source_text"] != "お茶" || result["translated_text"] != "茶" ||
		result["elapsed_ms"].(float64) < 0 || time.Since(time.UnixMilli(int64(result["created_at"].(float64)))) > 5*time.Second {
		t.Fatal(result)
	}

	f.call("PUT", "admin/deepseek-key", admin, keyInput{"english"}, 200)
	var form bytes.Buffer
	writer := multipart.NewWriter(&form)
	file, err := writer.CreateFormFile("image", "photo.jpg")
	if err != nil {
		t.Fatal(err)
	}
	data, err := base64.StdEncoding.DecodeString(png)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = file.Write(data); err != nil {
		t.Fatal(err)
	}
	if err = writer.WriteField("target_lang", " English "); err != nil {
		t.Fatal(err)
	}
	if err = writer.Close(); err != nil {
		t.Fatal(err)
	}
	second := f.request("POST", "/api/translate", user, writer.FormDataContentType(), &form, 200)
	if second["id"] != 2.0 || second["target_lang"] != "English" || second["translated_text"] != "Tea" {
		t.Fatal(second)
	}

	overview := f.call("GET", "admin/overview", admin, nil, 200)
	rows := overview["users"].([]any)
	if overview["images_stored_bytes"] != 0.0 || overview["translations_count"] != 2.0 || overview["users_count"] != 2.0 ||
		rows[0].(map[string]any)["translation_count"] != 2.0 || rows[1].(map[string]any)["translation_count"] != 0.0 {
		t.Fatal(overview)
	}
	list := func(token, query string) []any {
		return f.call("GET", "translations"+query, token, nil, 200)["items"].([]any)
	}
	if items := list(other, ""); len(items) != 0 {
		t.Fatal(items)
	}
	f.call("DELETE", "translations/2", other, nil, 404)
	items := list(user, "?limit=200")
	if len(items) != 2 {
		t.Fatal(items)
	}
	for i, expected := range []object{second, result} {
		record := items[i].(map[string]any)
		if len(record) != 5 {
			t.Fatal(record)
		}
		for _, key := range []string{"id", "target_lang", "source_text", "translated_text", "created_at"} {
			if record[key] != expected[key] {
				t.Fatal(record)
			}
		}
	}
	if items := list(user, "?limit=1"); len(items) != 1 || items[0].(map[string]any)["id"] != 2.0 {
		t.Fatal(items)
	}
	if items := list(user, "?before_id=2&limit=500"); len(items) != 1 || items[0].(map[string]any)["id"] != 1.0 {
		t.Fatal(items)
	}
	f.call("GET", "translations?before_id=-1", user, nil, 400)
	f.call("GET", "translations?limit=0", user, nil, 400)
	f.call("DELETE", "translations/2", user, nil, 200)
	if got := f.call("DELETE", "translations/2", user, nil, 404); got["code"] != "RECORD_NOT_FOUND" || got["error"] != "记录不存在" {
		t.Fatal(got)
	}
	if items := list(user, ""); len(items) != 1 || items[0].(map[string]any)["id"] != 1.0 {
		t.Fatal(items)
	}
}

func TestTranslationFailures(t *testing.T) {
	f := setup(t)
	admin := f.admin()
	user := f.create(admin, "user")
	for _, tc := range []struct {
		key                   string
		status                int
		code, message, detail string
	}{
		{"", 503, "API_KEY_UNSET", "服务端尚未配置 API Key", "请管理员在 Web 控制台填写 DeepSeek API Key 后重试。"},
		{"empty", 422, "NO_TEXT", "圈内没有识别到文字", "试着把整行文字完整地圈起来，笔迹闭合效果最好。"},
		{"blank", 502, "UPSTREAM_BAD_FORMAT", "翻译服务调用失败", "上游响应格式无效"},
		{"missing", 502, "UPSTREAM_BAD_FORMAT", "翻译服务调用失败", "上游响应格式无效"},
		{"whitespace", 502, "UPSTREAM_BAD_FORMAT", "翻译服务调用失败", "上游响应格式无效"},
		{"unauthorized", 502, "UPSTREAM_INVALID_KEY", "上游返回 401 Unauthorized", "DeepSeek API Key 无效，请在控制台更换。"},
		{"forbidden", 502, "UPSTREAM_INVALID_KEY", "上游返回 403 Forbidden", "DeepSeek API Key 无效，请在控制台更换。"},
		{"limited", 502, "UPSTREAM_FAILED", "翻译服务调用失败", "try later"},
		{"broken", 502, "UPSTREAM_BAD_FORMAT", "翻译服务调用失败", "上游响应格式无效"},
		{"echo", 502, "UPSTREAM_BAD_FORMAT", "翻译服务调用失败", "上游响应格式无效"},
	} {
		f.call("PUT", "admin/deepseek-key", admin, keyInput{tc.key}, 200)
		got := f.call("POST", "translate", user, object{"image_base64": png}, tc.status)
		if got["code"] != tc.code || got["error"] != tc.message || got["detail"] != tc.detail {
			t.Errorf("%q: %v", tc.key, got)
		}
	}
	for _, image := range []string{"invalid+@", "", "data:image/png;base64,SGVsbG8="} {
		f.call("POST", "translate", user, object{"image_base64": image}, 400)
	}
	f.call("POST", "translate", user, object{"image_base64": png, "target_lang": strings.Repeat("字", 65)}, 400)
	f.request("POST", "/api/translate", user, "application/json", io.LimitReader(strings.NewReader(strings.Repeat(" ", maxUpload+1)), maxUpload+1), 413)
	if items := f.call("GET", "translations", user, nil, 200)["items"].([]any); len(items) != 0 {
		t.Fatal(items)
	}
}

func TestDeleteDuringTranslation(t *testing.T) {
	f := setup(t)
	admin := f.admin()
	user := f.create(admin, "alice")
	f.call("PUT", "admin/deepseek-key", admin, keyInput{"valid"}, 200)

	// Remove the account after authentication but before the model replies.
	mock := mockDeepSeek(t)
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if err := f.store.DeleteUser(r.Context(), 1); err != nil {
			t.Error(err)
		}
		mock(w, r)
	}))
	defer upstream.Close()
	f.cfg.DeepSeekBaseURL = upstream.URL
	f.server = httptest.NewServer(newHandler(f.cfg, f.store))
	defer f.server.Close()
	got := f.call("POST", "translate", user, object{"image_base64": png}, 401)
	if got["code"] != "USER_DELETED" {
		t.Fatal(got)
	}
	if items, err := f.store.History(t.Context(), 1, 0, 200); err != nil || len(items) != 0 {
		t.Fatal("orphan translation", items, err)
	}
}
