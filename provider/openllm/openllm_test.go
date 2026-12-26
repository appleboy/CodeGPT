package openllm

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestNew_missingModel(t *testing.T) {
	if _, err := New(WithToken("k")); err == nil {
		t.Fatal("expected error for missing model")
	}
}

func TestNew_keylessLocalDefaults(t *testing.T) {
	c, err := New(WithModel("lite"))
	if err != nil {
		t.Fatalf("keyless client must be valid for the local daemon: %v", err)
	}
	if c.model != "lite" {
		t.Fatalf("model = %q", c.model)
	}
	cfg := newConfig()
	if cfg.baseURL != "http://127.0.0.1:8787/v1" {
		t.Fatalf("default base URL = %q", cfg.baseURL)
	}
}

func TestWithBaseURL_emptyKeepsDefault(t *testing.T) {
	cfg := newConfig(WithBaseURL(""))
	if cfg.baseURL != defaultBaseURL {
		t.Fatalf("empty base URL must keep the default, got %q", cfg.baseURL)
	}
	cfg = newConfig(WithBaseURL("https://www.openllm.sh/v1"))
	if cfg.baseURL != "https://www.openllm.sh/v1" {
		t.Fatalf("base URL = %q", cfg.baseURL)
	}
}

func newServer(t *testing.T, handler http.HandlerFunc) *Client {
	t.Helper()
	srv := httptest.NewServer(handler)
	t.Cleanup(srv.Close)
	c, err := New(
		WithToken("sk-llm-test.secret"),
		WithModel("lite"),
		WithBaseURL(srv.URL),
	)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func TestCompletion(t *testing.T) {
	c := newServer(t, func(w http.ResponseWriter, r *http.Request) {
		if got := r.Header.Get("Authorization"); got != "Bearer sk-llm-test.secret" {
			t.Errorf("Authorization header mismatch")
		}
		if r.URL.Path != "/chat/completions" {
			t.Errorf("path = %q", r.URL.Path)
		}
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(
			w,
			`{"choices":[{"message":{"content":"feat: hello"}}],"usage":{"total_tokens":7}}`,
		)
	})
	resp, err := c.Completion(t.Context(), "diff")
	if err != nil {
		t.Fatal(err)
	}
	if resp.Content != "feat: hello" || resp.Usage.TotalTokens != 7 {
		t.Fatalf("unexpected response: %+v", resp)
	}
}

func TestCompletion_noChoices(t *testing.T) {
	c := newServer(t, func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `{"choices":[]}`)
	})
	if _, err := c.Completion(t.Context(), "diff"); err == nil {
		t.Fatal("expected error when no choices are returned")
	}
}

func TestCompletion_authError(t *testing.T) {
	c := newServer(t, func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusUnauthorized)
		fmt.Fprint(
			w,
			`{"error":{"message":"[openllm] API key required. Run openllm login.","type":"auth_error"}}`,
		)
	})
	_, err := c.Completion(t.Context(), "diff")
	if err == nil || !strings.Contains(err.Error(), "openllm login") {
		t.Fatalf("expected the daemon auth hint to propagate, got %v", err)
	}
}

func TestCompletionStream(t *testing.T) {
	c := newServer(t, func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		fmt.Fprint(w, "data: {\"choices\":[{\"delta\":{\"content\":\"fix\"}}]}\n\n")
		fmt.Fprint(w, "data: {\"choices\":[{\"delta\":{\"content\":\": ok\"}}]}\n\n")
		fmt.Fprint(w, "data: {\"choices\":[],\"usage\":{\"total_tokens\":5}}\n\n")
		fmt.Fprint(w, "data: [DONE]\n\n")
	})
	var buf bytes.Buffer
	resp, err := c.CompletionStream(t.Context(), "diff", &buf)
	if err != nil {
		t.Fatal(err)
	}
	if buf.String() != "fix: ok" || resp.Content != "fix: ok" || resp.Usage.TotalTokens != 5 {
		t.Fatalf("stream = %q, resp = %+v", buf.String(), resp)
	}
}

func TestGetSummaryPrefix(t *testing.T) {
	c := newServer(t, func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(
			w,
			`{"choices":[{"message":{"tool_calls":[{"id":"1","type":"function","function":{"name":"get_summary_prefix","arguments":"{\"prefix\":\"feat\",\"scope\":\"cmd\"}"}}]}}]}`,
		)
	})
	resp, err := c.GetSummaryPrefix(t.Context(), "diff")
	if err != nil {
		t.Fatal(err)
	}
	if resp.Content != "feat(cmd)" {
		t.Fatalf("content = %q", resp.Content)
	}
}

func TestGetSummaryPrefix_fallback(t *testing.T) {
	calls := 0
	c := newServer(t, func(w http.ResponseWriter, _ *http.Request) {
		calls++
		w.Header().Set("Content-Type", "application/json")
		if calls == 1 {
			w.WriteHeader(http.StatusBadRequest)
			fmt.Fprint(w, `{"error":{"message":"tools unsupported"}}`)
			return
		}
		fmt.Fprint(w, `{"choices":[{"message":{"content":"chore"}}]}`)
	})
	resp, err := c.GetSummaryPrefix(t.Context(), "diff")
	if err != nil {
		t.Fatal(err)
	}
	if resp.Content != "chore" || calls != 2 {
		t.Fatalf("content = %q, calls = %d", resp.Content, calls)
	}
}

func TestCompletion_reasoningOnly(t *testing.T) {
	c := newServer(t, func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `{"choices":[{"message":{"content":"","reasoning_content":"thinking"}}]}`)
	})
	if resp, err := c.Completion(t.Context(), "diff"); err == nil {
		t.Fatalf("reasoning must not be returned as the answer, got %+v", resp)
	}
}

func TestCompletionStream_ignoresReasoning(t *testing.T) {
	c := newServer(t, func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		fmt.Fprint(w, "data: {\"choices\":[{\"delta\":{\"reasoning_content\":\"thinking\"}}]}\n\n")
		fmt.Fprint(w, "data: {\"choices\":[{\"delta\":{\"content\":\"answer\"}}]}\n\n")
		fmt.Fprint(w, "data: [DONE]\n\n")
	})
	var buf bytes.Buffer
	resp, err := c.CompletionStream(t.Context(), "diff", &buf)
	if err != nil {
		t.Fatal(err)
	}
	if resp.Content != "answer" || buf.String() != "answer" {
		t.Fatalf("stream = %q, content = %q", buf.String(), resp.Content)
	}
}

func TestCompletionStream_empty(t *testing.T) {
	c := newServer(t, func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		fmt.Fprint(w, "data: {\"choices\":[],\"usage\":{\"total_tokens\":5}}\n\ndata: [DONE]\n\n")
	})
	if _, err := c.CompletionStream(t.Context(), "diff", &bytes.Buffer{}); err == nil {
		t.Fatal("expected error for an empty stream")
	}
}

func TestGetSummaryPrefix_unusableToolReply(t *testing.T) {
	toolCall := func(args string) string {
		data, err := json.Marshal(args)
		if err != nil {
			t.Fatal(err)
		}
		return `{"tool_calls":[{"id":"1","type":"function","function":{"name":"get_summary_prefix","arguments":` +
			string(
				data,
			) + `}}]}`
	}
	tests := []struct {
		name      string
		message   string
		want      string
		wantCalls int
	}{
		{"truncated arguments", toolCall(`{"prefix":"fe`), "chore", 2},
		{"empty arguments", toolCall(""), "chore", 2},
		{"empty prefix", toolCall(`{"prefix":"","scope":"cmd"}`), "chore", 2},
		{"no tool call and no content", `{"content":""}`, "chore", 2},
		{"empty scope", toolCall(`{"prefix":"feat","scope":" "}`), "feat", 1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			calls := 0
			c := newServer(t, func(w http.ResponseWriter, _ *http.Request) {
				calls++
				w.Header().Set("Content-Type", "application/json")
				message := tt.message
				if calls > 1 {
					message = `{"content":"chore"}`
				}
				fmt.Fprintf(w, `{"choices":[{"message":%s}]}`, message)
			})
			resp, err := c.GetSummaryPrefix(t.Context(), "diff")
			if err != nil {
				t.Fatal(err)
			}
			if resp.Content != tt.want || calls != tt.wantCalls {
				t.Fatalf("content = %q, calls = %d", resp.Content, calls)
			}
		})
	}
}

func TestWithTemperature(t *testing.T) {
	for _, tt := range []struct {
		in       float32
		min, max float32
	}{
		{in: -1, min: defaultTemperature, max: defaultTemperature},
		{in: 0, min: 0, max: 0.001},
		{in: 0.5, min: 0.5, max: 0.5},
	} {
		c, err := New(WithModel("lite"), WithTemperature(tt.in))
		if err != nil {
			t.Fatal(err)
		}
		data, err := json.Marshal(c.newBaseRequest("diff"))
		if err != nil {
			t.Fatal(err)
		}
		var body struct {
			Temperature *float32 `json:"temperature"`
		}
		if err := json.Unmarshal(data, &body); err != nil {
			t.Fatal(err)
		}
		if body.Temperature == nil || *body.Temperature < tt.min || *body.Temperature > tt.max {
			t.Errorf("WithTemperature(%v) sent %s", tt.in, data)
		}
	}
}

func TestIsLoopbackURL(t *testing.T) {
	for rawURL, want := range map[string]bool{
		defaultBaseURL:              true,
		"http://localhost:8787/v1":  true,
		"http://[::1]:8787/v1":      true,
		"https://www.openllm.sh/v1": false,
		"http://192.168.1.5:8787":   false,
		"":                          false,
	} {
		if got := isLoopbackURL(rawURL); got != want {
			t.Errorf("isLoopbackURL(%q) = %v, want %v", rawURL, got, want)
		}
	}
}

func TestNew_proxy(t *testing.T) {
	proxied := 0
	proxySrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		proxied++
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `{"choices":[{"message":{"content":"proxied"}}]}`)
	}))
	defer proxySrv.Close()
	daemon := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `{"choices":[{"message":{"content":"direct"}}]}`)
	}))
	defer daemon.Close()
	for baseURL, want := range map[string]string{
		daemon.URL:               "direct",
		"http://openllm.test/v1": "proxied",
	} {
		c, err := New(WithModel("lite"), WithBaseURL(baseURL), WithProxyURL(proxySrv.URL))
		if err != nil {
			t.Fatal(err)
		}
		resp, err := c.Completion(t.Context(), "diff")
		if err != nil {
			t.Fatal(err)
		}
		if resp.Content != want {
			t.Errorf("%s: content = %q, want %q", baseURL, resp.Content, want)
		}
	}
	if proxied != 1 {
		t.Errorf("proxied requests = %d, want 1", proxied)
	}
}
