package openllm

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/url"
	"strings"

	"github.com/appleboy/CodeGPT/core"
	"github.com/appleboy/CodeGPT/core/transport"
	"github.com/appleboy/CodeGPT/proxy"
	"github.com/appleboy/CodeGPT/version"

	openai "github.com/sashabaranov/go-openai"
)

var _ core.Generative = (*Client)(nil)

// errEmptyContent is returned when the model produced no answer text, for
// example when a reasoning model spends its whole token budget on thinking.
var errEmptyContent = errors.New(
	"empty response from OpenLLM gateway; reasoning models may need a higher openai.max_tokens",
)

// Client wraps an OpenAI-compatible client configured to talk to OpenLLM,
// a gateway that routes API keys, OAuth subscription accounts, and local
// models through one format-agnostic endpoint. The same go-openai SDK works
// unchanged because OpenLLM serves the OpenAI Chat Completions format.
type Client struct {
	client           *openai.Client
	model            string
	maxTokens        int
	temperature      float32
	topP             float32
	frequencyPenalty float32
	presencePenalty  float32
}

// newBaseRequest builds a ChatCompletionRequest with the client's model parameters.
func (c *Client) newBaseRequest(content string) openai.ChatCompletionRequest {
	return openai.ChatCompletionRequest{
		Model:               c.model,
		MaxCompletionTokens: c.maxTokens,
		Temperature:         c.temperature,
		TopP:                c.topP,
		FrequencyPenalty:    c.frequencyPenalty,
		PresencePenalty:     c.presencePenalty,
		Messages: []openai.ChatCompletionMessage{
			{
				Role:    openai.ChatMessageRoleAssistant,
				Content: "You are a helpful assistant.",
			},
			{
				Role:    openai.ChatMessageRoleUser,
				Content: content,
			},
		},
	}
}

// convertUsage converts an openai.Usage to a core.Usage.
func convertUsage(u openai.Usage) core.Usage {
	return core.Usage{
		PromptTokens:            u.PromptTokens,
		CompletionTokens:        u.CompletionTokens,
		TotalTokens:             u.TotalTokens,
		CompletionTokensDetails: u.CompletionTokensDetails,
		PromptTokensDetails:     u.PromptTokensDetails,
	}
}

// Completion generates a non-streaming completion via OpenLLM.
func (c *Client) Completion(ctx context.Context, content string) (*core.Response, error) {
	resp, err := c.client.CreateChatCompletion(ctx, c.newBaseRequest(content))
	if err != nil {
		return nil, err
	}
	if len(resp.Choices) == 0 {
		return nil, errors.New("no choices returned from OpenLLM gateway")
	}

	// ReasoningContent is deliberately ignored: it is not part of the answer.
	text := resp.Choices[0].Message.Content
	if strings.TrimSpace(text) == "" {
		return nil, errEmptyContent
	}

	return &core.Response{
		Content: text,
		Usage:   convertUsage(resp.Usage),
	}, nil
}

// CompletionStream streams completion tokens to the writer as they arrive.
func (c *Client) CompletionStream(
	ctx context.Context,
	content string,
	w io.Writer,
) (*core.Response, error) {
	req := c.newBaseRequest(content)
	req.Stream = true
	req.StreamOptions = &openai.StreamOptions{IncludeUsage: true}

	stream, err := c.client.CreateChatCompletionStream(ctx, req)
	if err != nil {
		return nil, err
	}
	defer stream.Close()

	var sb strings.Builder
	var usage openai.Usage
	for {
		chunk, err := stream.Recv()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, err
		}

		if chunk.Usage != nil {
			usage = *chunk.Usage
		}

		if len(chunk.Choices) > 0 {
			// ReasoningContent is deliberately ignored: it is not part of the answer.
			if text := chunk.Choices[0].Delta.Content; text != "" {
				sb.WriteString(text)
				if _, err := io.WriteString(w, text); err != nil {
					return nil, fmt.Errorf("writing streamed completion: %w", err)
				}
			}
		}
	}

	if strings.TrimSpace(sb.String()) == "" {
		return nil, errEmptyContent
	}

	return &core.Response{
		Content: sb.String(),
		Usage:   convertUsage(usage),
	}, nil
}

// GetSummaryPrefix uses OpenAI-format function calling through OpenLLM to
// extract a conventional commit prefix. Falls back to plain completion if the
// backing model does not support tool/function calls or returns no usable prefix.
func (c *Client) GetSummaryPrefix(ctx context.Context, content string) (*core.Response, error) {
	req := c.newBaseRequest(content)
	req.Tools = []openai.Tool{
		{
			Type:     openai.ToolTypeFunction,
			Function: &summaryPrefixFunc,
		},
	}
	req.ToolChoice = openai.ToolChoice{
		Type: openai.ToolTypeFunction,
		Function: openai.ToolFunction{
			Name: summaryPrefixFunc.Name,
		},
	}

	resp, err := c.client.CreateChatCompletion(ctx, req)
	if err != nil {
		// Function calling not supported by the backing model; fall back to plain completion.
		return c.Completion(ctx, content)
	}

	if len(resp.Choices) == 0 {
		return nil, errors.New("no choices returned from OpenLLM gateway")
	}

	msg := resp.Choices[0].Message
	usage := convertUsage(resp.Usage)

	if len(msg.ToolCalls) == 0 {
		if strings.TrimSpace(msg.Content) == "" {
			return c.Completion(ctx, content)
		}
		return &core.Response{
			Content: msg.Content,
			Usage:   usage,
		}, nil
	}

	prefix, err := parseSummaryPrefix(msg.ToolCalls[len(msg.ToolCalls)-1].Function.Arguments)
	if err != nil {
		return c.Completion(ctx, content)
	}
	return &core.Response{
		Content: prefix,
		Usage:   usage,
	}, nil
}

// isLoopbackURL reports whether rawURL points at the local machine.
func isLoopbackURL(rawURL string) bool {
	u, err := url.Parse(rawURL)
	if err != nil {
		return false
	}
	host := u.Hostname()
	return strings.EqualFold(host, "localhost") || net.ParseIP(host).IsLoopback()
}

// New creates a new OpenLLM client that connects to the OpenLLM gateway.
func New(opts ...Option) (*Client, error) {
	cfg := newConfig(opts...)
	if err := cfg.valid(); err != nil {
		return nil, err
	}

	engine := &Client{
		model:            cfg.model,
		maxTokens:        cfg.maxTokens,
		temperature:      cfg.temperature,
		topP:             cfg.topP,
		frequencyPenalty: cfg.frequencyPenalty,
		presencePenalty:  cfg.presencePenalty,
	}

	c := openai.DefaultConfig(cfg.token)
	c.BaseURL = cfg.baseURL

	// A proxy cannot reach the local daemon, so connect to it directly.
	if isLoopbackURL(cfg.baseURL) {
		cfg.proxyURL, cfg.socksURL = "", ""
	}

	httpClient, err := proxy.New(
		proxy.WithProxyURL(cfg.proxyURL),
		proxy.WithSocksURL(cfg.socksURL),
		proxy.WithSkipVerify(cfg.skipVerify),
		proxy.WithTimeout(cfg.timeout),
		proxy.WithHeaders(cfg.headers),
	)
	if err != nil {
		return nil, fmt.Errorf("can't create a new HTTP client: %w", err)
	}

	httpClient.Transport = &transport.DefaultHeaderTransport{
		Origin:     httpClient.Transport,
		Header:     nil,
		AppName:    version.App,
		AppVersion: version.Version,
	}

	c.HTTPClient = httpClient
	engine.client = openai.NewClientWithConfig(c)

	return engine, nil
}
