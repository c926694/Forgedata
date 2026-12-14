package llm

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/c926694/Forgedata/backend/internal/config"
	"github.com/c926694/Forgedata/backend/internal/infra/metrics"
	"github.com/openai/openai-go/v3"
	"github.com/openai/openai-go/v3/option"
)

type Client struct {
	sdk   openai.Client
	model string
}

func NewClient(cfg config.OpenAI) (*Client, error) {
	if cfg.BaseURL == "" || cfg.APIKey == "" || cfg.Model == "" {
		return nil, errors.New("缺少 OPENAI_BASE_URL / OPENAI_API_KEY / OPENAI_MODEL 配置")
	}
	opts := []option.RequestOption{
		option.WithBaseURL(cfg.BaseURL),
		option.WithAPIKey(cfg.APIKey),
		option.WithMaxRetries(1),
	}
	if strings.Contains(cfg.BaseURL, "api.deepseek.com") {
		opts = append(opts, option.WithJSONSet("thinking.type", "disabled"))
	}
	return &Client{sdk: openai.NewClient(opts...), model: cfg.Model}, nil
}

func (c *Client) ModelName() string { return c.model }

// Complete 发送结构化 JSON 请求并上报模型耗时与 Token 用量。
func (c *Client) Complete(ctx context.Context, prompt string, input, out any) (map[string]any, error) {
	start := time.Now()
	raw, err := json.Marshal(input)
	if err != nil {
		return nil, err
	}
	response, err := c.sdk.Chat.Completions.New(ctx, openai.ChatCompletionNewParams{
		Model:       c.model,
		Temperature: openai.Float(0),
		MaxTokens:   openai.Int(3500),
		Messages: []openai.ChatCompletionMessageParamUnion{
			openai.SystemMessage(prompt),
			openai.UserMessage(string(raw)),
		},
	}, option.WithJSONSet("response_format.type", "json_object"))
	metrics.ObserveStage("model", start, err)
	if err != nil {
		return nil, err
	}
	if len(response.Choices) == 0 {
		return nil, errors.New("模型未返回回答")
	}
	metrics.Tokens.WithLabelValues("input").Add(float64(response.Usage.PromptTokens))
	metrics.Tokens.WithLabelValues("output").Add(float64(response.Usage.CompletionTokens))

	usage := map[string]any{
		"model":        c.model,
		"inputTokens":  response.Usage.PromptTokens,
		"outputTokens": response.Usage.CompletionTokens,
	}
	return usage, json.Unmarshal([]byte(response.Choices[0].Message.Content), out)
}
