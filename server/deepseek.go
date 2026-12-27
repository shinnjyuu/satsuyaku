package main

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"time"
)

const model = "deepseek-flash"
const systemPrompt = `你是一个精准的拍照圈选翻译助手。用户在图片上用手绘笔迹（如黑芯白边线条、红线圈或涂抹框）圈出了需要翻译的文字区域。请结合全图语境，仅提取并翻译被手绘线条圈出或标出区域内的文字，忽略圈外无关文字。若圈选处没有任何可识别文字，设 no_text 为 true。必须严格输出 JSON 对象：{"source_text":"识别出的原文（多行用\n分隔）","translated_text":"翻译后的目标语言译文（多行用\n分隔）","no_text":false}`

func translationRequest(lang, dataURL string) object {
	return object{
		"model": model, "temperature": 0.1, "response_format": object{"type": "json_object"},
		"thinking": object{"type": "disabled"},
		"messages": []object{
			{"role": "system", "content": systemPrompt},
			{"role": "user", "content": []object{
				{"type": "text", "text": "请将图中手绘圈出区域内的文字翻译为：" + lang + "。无需输出解释，仅返回 JSON。"},
				{"type": "image_url", "image_url": object{"url": dataURL}},
			}},
		},
	}
}

type upstreamResult struct {
	status  int
	body    []byte
	problem string
}

func (a *api) chat(ctx context.Context, key string, body object, timeout time.Duration) upstreamResult {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	payload, err := json.Marshal(body)
	if err != nil {
		return upstreamResult{problem: "无法编码请求"}
	}
	req, err := http.NewRequestWithContext(ctx, "POST", a.cfg.DeepSeekBaseURL+"/chat/completions", bytes.NewReader(payload))
	if err != nil {
		return upstreamResult{problem: "上游地址无效"}
	}
	req.Header.Set("Authorization", "Bearer "+key)
	req.Header.Set("Content-Type", "application/json")
	resp, err := a.client.Do(req)
	if err != nil {
		return upstreamResult{problem: "无法连接上游服务或请求超时"}
	}
	defer resp.Body.Close()
	res := upstreamResult{status: resp.StatusCode}
	const limit = 2 << 20
	res.body, err = io.ReadAll(io.LimitReader(resp.Body, limit+1))
	if err != nil {
		res.problem = "读取上游响应失败"
	} else if len(res.body) > limit {
		res.problem = "上游响应超过 2 MiB"
	} else if res.status < 200 || res.status >= 300 {
		var apiError struct {
			Error struct {
				Message string `json:"message"`
			} `json:"error"`
		}
		res.problem = resp.Status
		if json.Unmarshal(res.body, &apiError) == nil && apiError.Error.Message != "" {
			message := []rune(strings.ReplaceAll(apiError.Error.Message, key, "***"))
			res.problem = string(message[:min(200, len(message))])
		}
	}
	return res
}

func (res upstreamResult) invalidKey() bool {
	return res.status == 401 || res.status == 403
}

func (a *api) probe(w http.ResponseWriter, r *http.Request) {
	var in keyInput
	if !readJSON(w, r, &in, true) {
		return
	}
	key := strings.TrimSpace(in.Key)
	if key == "" {
		stored, err := a.store.APIKey(r.Context())
		if err != nil {
			internalError(w)
			return
		}
		key = strings.TrimSpace(stored)
	}
	if key == "" {
		respond(w, 400, object{"ok": false, "code": "API_KEY_UNSET", "status_code": 400, "latency_ms": 0, "message": "尚未配置 API Key"})
		return
	}
	start := time.Now()
	res := a.chat(r.Context(), key, object{
		"model": model, "messages": []object{{"role": "user", "content": "ping"}}, "max_tokens": 4,
		"thinking": object{"type": "disabled"},
	}, 15*time.Second)
	status, message, code := res.status, res.problem, "UPSTREAM_ERROR"
	if res.invalidKey() {
		code, message = "INVALID_KEY", "Key 无效或已被吊销"
	} else if message == "" {
		var reply struct {
			Choices []json.RawMessage `json:"choices"`
			ID      string            `json:"id"`
		}
		if json.Unmarshal(res.body, &reply) != nil || (reply.Choices == nil && strings.TrimSpace(reply.ID) == "") {
			res.problem = "上游响应格式无效"
			code, status, message = "BAD_FORMAT", 502, res.problem
		} else {
			code, message = "OK", model+" 可用"
		}
	} else if status >= 200 && status < 300 {
		status = 502
	}
	respond(w, 200, object{"code": code, "ok": res.problem == "", "status_code": status, "latency_ms": time.Since(start).Milliseconds(), "message": message})
}

type selection struct {
	Source     string `json:"source_text"`
	Translated string `json:"translated_text"`
	NoText     bool   `json:"no_text"`
}

func parseSelection(body []byte) (selection, bool) {
	var envelope struct {
		Choices []struct {
			Message struct {
				Content string `json:"content"`
			} `json:"message"`
		} `json:"choices"`
	}
	var result selection
	if json.Unmarshal(body, &envelope) != nil || len(envelope.Choices) == 0 {
		return result, false
	}
	content := strings.TrimSpace(envelope.Choices[0].Message.Content)
	if json.Unmarshal([]byte(content), &result) != nil {
		return result, false
	}
	for _, text := range []string{result.Source, result.Translated} {
		if len(text) > 32000 || strings.Contains(strings.ToLower(text), "data:image/") {
			return result, false
		}
	}
	return result, result.NoText || (strings.TrimSpace(result.Source) != "" && strings.TrimSpace(result.Translated) != "")
}
