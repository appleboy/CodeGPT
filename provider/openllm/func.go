package openllm

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/appleboy/com/bytesconv"
	openai "github.com/sashabaranov/go-openai"
	"github.com/sashabaranov/go-openai/jsonschema"
)

// summaryPrefixFunc defines the OpenAI function-calling schema for extracting
// a conventional commit prefix and scope from a diff summary.
var summaryPrefixFunc = openai.FunctionDefinition{
	Name: "get_summary_prefix",
	Parameters: jsonschema.Definition{
		Type: jsonschema.Object,
		Properties: map[string]jsonschema.Definition{
			"prefix": {
				Type: jsonschema.String,
				Enum: []string{
					"build", "chore", "ci",
					"docs", "feat", "fix",
					"perf", "refactor", "style",
					"test",
				},
			},
			"scope": {
				Type:        jsonschema.String,
				Description: "A short lowercase word identifying the module, package, or component most central to the change",
			},
		},
		Required: []string{"prefix", "scope"},
	},
}

type summaryPrefixParams struct {
	Prefix string `json:"prefix"`
	Scope  string `json:"scope"`
}

// parseSummaryPrefix turns tool-call arguments into a conventional commit
// prefix, omitting the parentheses when the model returns no scope. Arguments
// come from the model, so they may be truncated or incomplete.
func parseSummaryPrefix(data string) (string, error) {
	var args summaryPrefixParams
	if err := json.Unmarshal(bytesconv.StrToBytes(data), &args); err != nil {
		return "", fmt.Errorf("invalid summary prefix arguments: %w", err)
	}
	prefix := strings.TrimSpace(args.Prefix)
	if prefix == "" {
		return "", errors.New("summary prefix is empty")
	}
	if scope := strings.TrimSpace(args.Scope); scope != "" {
		return prefix + "(" + scope + ")", nil
	}
	return prefix, nil
}
