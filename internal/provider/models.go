package provider

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"quiz-generator/internal/config"
)

// FetchModels queries the provider's model-list endpoint and returns the
// available model IDs. Supported: deepseek/openai (data[].id), gemini
// (models[].name, "models/" prefix stripped), claude (data[].id).
func FetchModels(ctx context.Context, name string, cfg config.ProviderConfig) ([]string, error) {
	if cfg.APIKey == "" {
		return nil, fmt.Errorf("%s API key 未配置，请先在设置中填写", name)
	}
	client := &http.Client{Timeout: 30 * time.Second}

	var url string
	var authHeader, authValue string
	switch name {
	case "deepseek", "openai":
		url = strings.TrimSuffix(cfg.BaseURL, "/") + "/models"
		authHeader, authValue = "Authorization", "Bearer "+cfg.APIKey
	case "gemini":
		url = strings.TrimSuffix(cfg.BaseURL, "/") + "/models?key=" + cfg.APIKey
	case "claude":
		url = strings.TrimSuffix(cfg.BaseURL, "/") + "/v1/models"
		authHeader, authValue = "x-api-key", cfg.APIKey
	default:
		return nil, fmt.Errorf("不支持的厂商: %s", name)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	if authHeader != "" {
		req.Header.Set(authHeader, authValue)
	}

	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("%s: 获取模型列表失败: %w", name, err)
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("%s: HTTP %d: %s", name, resp.StatusCode, truncate(string(data), 200))
	}

	var ids []string
	switch name {
	case "deepseek", "openai", "claude":
		var parsed struct {
			Data []struct {
				ID string `json:"id"`
			} `json:"data"`
		}
		if err := json.Unmarshal(data, &parsed); err != nil {
			return nil, fmt.Errorf("%s: 解析模型列表失败: %w", name, err)
		}
		for _, m := range parsed.Data {
			if m.ID != "" {
				ids = append(ids, m.ID)
			}
		}
	case "gemini":
		var parsed struct {
			Models []struct {
				Name string `json:"name"`
			} `json:"models"`
		}
		if err := json.Unmarshal(data, &parsed); err != nil {
			return nil, fmt.Errorf("gemini: 解析模型列表失败: %w", err)
		}
		for _, m := range parsed.Models {
			id := strings.TrimPrefix(m.Name, "models/")
			if id != "" {
				ids = append(ids, id)
			}
		}
	}
	if len(ids) == 0 {
		return nil, fmt.Errorf("%s: 返回的模型列表为空", name)
	}
	return ids, nil
}
