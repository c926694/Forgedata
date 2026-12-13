package agent

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/c926694/Forgedata/backend/internal/monitoring"
	"github.com/c926694/Forgedata/backend/internal/platform"
	"github.com/openai/openai-go/v3"
	"github.com/openai/openai-go/v3/option"
	"strings"
)

type Model struct {
	client openai.Client
	name   string
}

func NewModel() *Model {
	base := platform.Env("OPENAI_BASE_URL")
	opts := []option.RequestOption{option.WithBaseURL(base), option.WithAPIKey(platform.Env("OPENAI_API_KEY")), option.WithMaxRetries(1)}
	if strings.Contains(base, "api.deepseek.com") {
		opts = append(opts, option.WithJSONSet("thinking.type", "disabled"))
	}
	return &Model{client: openai.NewClient(opts...), name: platform.Env("OPENAI_MODEL")}
}
func (m *Model) complete(ctx context.Context, prompt string, input, out any) (Data, error) {
	raw, err := json.Marshal(input)
	if err != nil {
		return nil, err
	}
	response, err := m.client.Chat.Completions.New(ctx, openai.ChatCompletionNewParams{
		Model: m.name, Temperature: openai.Float(0), MaxTokens: openai.Int(3500),
		Messages: []openai.ChatCompletionMessageParamUnion{openai.SystemMessage(prompt), openai.UserMessage(string(raw))},
	}, option.WithJSONSet("response_format.type", "json_object"))
	if err != nil {
		return nil, err
	}
	if len(response.Choices) == 0 {
		return nil, errors.New("模型未返回回答")
	}
	monitoring.Tokens.WithLabelValues("input").Add(float64(response.Usage.PromptTokens))
	monitoring.Tokens.WithLabelValues("output").Add(float64(response.Usage.CompletionTokens))

	return Data{"model": m.name, "inputTokens": response.Usage.PromptTokens, "outputTokens": response.Usage.CompletionTokens}, json.Unmarshal([]byte(response.Choices[0].Message.Content), out)
}
