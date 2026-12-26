package cmd

import (
	"errors"
	"fmt"
	"strings"

	"github.com/appleboy/CodeGPT/util"

	"github.com/fatih/color"
	"github.com/spf13/cobra"
	"github.com/spf13/viper"
)

func init() {
	configCmd.AddCommand(configSetCmd)
	configSetCmd.Flags().StringP("base_url", "b", "", availableKeys["openai.base_url"])
	configSetCmd.Flags().StringP("api_key", "k", "", availableKeys["openai.api_key"])
	configSetCmd.Flags().String("api_key_helper", "", availableKeys["openai.api_key_helper"])
	configSetCmd.Flags().
		Int("api_key_helper_refresh_interval", 900, availableKeys["openai.api_key_helper_refresh_interval"])
	configSetCmd.Flags().StringP("model", "m", "gpt-4o", availableKeys["openai.model"])
	configSetCmd.Flags().StringP("lang", "l", "en", availableKeys["openai.lang"])
	configSetCmd.Flags().StringP("org_id", "o", "", availableKeys["openai.org_id"])
	configSetCmd.Flags().StringP("proxy", "", "", availableKeys["openai.proxy"])
	configSetCmd.Flags().StringP("socks", "", "", availableKeys["openai.socks"])
	configSetCmd.Flags().DurationP("timeout", "t", defaultTimeout, availableKeys["openai.timeout"])
	configSetCmd.Flags().StringP("template_file", "", "", availableKeys["git.template_file"])
	configSetCmd.Flags().StringP("template_string", "", "", availableKeys["git.template_string"])
	configSetCmd.Flags().IntP("diff_unified", "", 3, availableKeys["git.diff_unified"])
	configSetCmd.Flags().StringP("exclude_list", "", "", availableKeys["git.exclude_list"])
	configSetCmd.Flags().IntP("max_tokens", "", 300, availableKeys["openai.max_tokens"])
	configSetCmd.Flags().Float32P("temperature", "", 1.0, availableKeys["openai.temperature"])
	configSetCmd.Flags().Float32P("top_p", "", 1.0, availableKeys["openai.top_p"])
	configSetCmd.Flags().
		Float32P("frequency_penalty", "", 0.0, availableKeys["openai.frequency_penalty"])
	configSetCmd.Flags().
		Float32P("presence_penalty", "", 0.0, availableKeys["openai.presence_penalty"])
	configSetCmd.Flags().StringP("provider", "", "openai", availableKeys["openai.provider"])
	configSetCmd.Flags().BoolP("skip_verify", "", false, availableKeys["openai.skip_verify"])
	configSetCmd.Flags().StringP("headers", "", "", availableKeys["openai.headers"])
	configSetCmd.Flags().StringP("api_version", "", "", availableKeys["openai.api_version"])
	configSetCmd.Flags().StringP("prompt_folder", "", "", availableKeys["prompt.folder"])
	// Gemini flags
	configSetCmd.Flags().String("gemini.project_id", "", availableKeys["gemini.project_id"])
	configSetCmd.Flags().String("gemini.location", "", availableKeys["gemini.location"])
	configSetCmd.Flags().
		String("gemini.backend", "BackendGeminiAPI", availableKeys["gemini.backend"])
	configSetCmd.Flags().String("gemini.api_key", "", availableKeys["gemini.api_key"])
	configSetCmd.Flags().String("gemini.api_key_helper", "", availableKeys["gemini.api_key_helper"])
	configSetCmd.Flags().
		Int("gemini.api_key_helper_refresh_interval", 900, availableKeys["gemini.api_key_helper_refresh_interval"])
	// LiteLLM flags
	configSetCmd.Flags().String("litellm.api_key", "", availableKeys["litellm.api_key"])
	configSetCmd.Flags().
		String("litellm.api_key_helper", "", availableKeys["litellm.api_key_helper"])
	configSetCmd.Flags().
		Int("litellm.api_key_helper_refresh_interval", 900, availableKeys["litellm.api_key_helper_refresh_interval"])
	configSetCmd.Flags().
		String("litellm.base_url", "http://localhost:4000/v1", availableKeys["litellm.base_url"])
	// OpenLLM flags
	configSetCmd.Flags().String("openllm.api_key", "", availableKeys["openllm.api_key"])
	configSetCmd.Flags().
		String("openllm.base_url", "http://127.0.0.1:8787/v1", availableKeys["openllm.base_url"])

	_ = viper.BindPFlag("openai.base_url", configSetCmd.Flags().Lookup("base_url"))
	_ = viper.BindPFlag("openai.org_id", configSetCmd.Flags().Lookup("org_id"))
	_ = viper.BindPFlag("openai.api_key", configSetCmd.Flags().Lookup("api_key"))
	_ = viper.BindPFlag("openai.api_key_helper", configSetCmd.Flags().Lookup("api_key_helper"))
	_ = viper.BindPFlag(
		"openai.api_key_helper_refresh_interval",
		configSetCmd.Flags().Lookup("api_key_helper_refresh_interval"),
	)
	_ = viper.BindPFlag("openai.model", configSetCmd.Flags().Lookup("model"))
	_ = viper.BindPFlag("openai.proxy", configSetCmd.Flags().Lookup("proxy"))
	_ = viper.BindPFlag("openai.socks", configSetCmd.Flags().Lookup("socks"))
	_ = viper.BindPFlag("openai.timeout", configSetCmd.Flags().Lookup("timeout"))
	_ = viper.BindPFlag("openai.max_tokens", configSetCmd.Flags().Lookup("max_tokens"))
	_ = viper.BindPFlag("openai.temperature", configSetCmd.Flags().Lookup("temperature"))
	_ = viper.BindPFlag("output.lang", configSetCmd.Flags().Lookup("lang"))
	_ = viper.BindPFlag("git.diff_unified", configSetCmd.Flags().Lookup("diff_unified"))
	_ = viper.BindPFlag("git.exclude_list", configSetCmd.Flags().Lookup("exclude_list"))
	_ = viper.BindPFlag("git.template_file", configSetCmd.Flags().Lookup("template_file"))
	_ = viper.BindPFlag("git.template_string", configSetCmd.Flags().Lookup("template_string"))
	_ = viper.BindPFlag("openai.provider", configSetCmd.Flags().Lookup("provider"))
	_ = viper.BindPFlag("openai.skip_verify", configSetCmd.Flags().Lookup("skip_verify"))
	_ = viper.BindPFlag("openai.headers", configSetCmd.Flags().Lookup("headers"))
	_ = viper.BindPFlag("openai.api_version", configSetCmd.Flags().Lookup("api_version"))
	_ = viper.BindPFlag("prompt.folder", configSetCmd.Flags().Lookup("prompt_folder"))
	_ = viper.BindPFlag("gemini.project_id", configSetCmd.Flags().Lookup("gemini.project_id"))
	_ = viper.BindPFlag("gemini.location", configSetCmd.Flags().Lookup("gemini.location"))
	_ = viper.BindPFlag("gemini.backend", configSetCmd.Flags().Lookup("gemini.backend"))
	_ = viper.BindPFlag("gemini.api_key", configSetCmd.Flags().Lookup("gemini.api_key"))
	_ = viper.BindPFlag(
		"gemini.api_key_helper",
		configSetCmd.Flags().Lookup("gemini.api_key_helper"),
	)
	_ = viper.BindPFlag(
		"gemini.api_key_helper_refresh_interval",
		configSetCmd.Flags().Lookup("gemini.api_key_helper_refresh_interval"),
	)
	_ = viper.BindPFlag("litellm.api_key", configSetCmd.Flags().Lookup("litellm.api_key"))
	_ = viper.BindPFlag(
		"litellm.api_key_helper",
		configSetCmd.Flags().Lookup("litellm.api_key_helper"),
	)
	_ = viper.BindPFlag(
		"litellm.api_key_helper_refresh_interval",
		configSetCmd.Flags().Lookup("litellm.api_key_helper_refresh_interval"),
	)
	_ = viper.BindPFlag("litellm.base_url", configSetCmd.Flags().Lookup("litellm.base_url"))
	_ = viper.BindPFlag("openllm.api_key", configSetCmd.Flags().Lookup("openllm.api_key"))
	_ = viper.BindPFlag("openllm.base_url", configSetCmd.Flags().Lookup("openllm.base_url"))
}

// configSetCmd updates the config value.
// It takes at least two arguments, the first one being the key and the second one being the value.
// If the key is not available, it returns an error message.
// If the key is "git.exclude_list", it sets the value as a slice of strings.
// It writes the config to file and prints a success message with the config file location.
var configSetCmd = &cobra.Command{
	Use:   "set",
	Short: "update the config value",
	Args:  cobra.MinimumNArgs(2),
	RunE: func(cmd *cobra.Command, args []string) error {
		// Check if key is available
		if _, ok := availableKeys[args[0]]; !ok {
			return errors.New(
				"config key is not available, please use `codegpt config list` to see the available keys",
			)
		}

		// Keys passed as flags go to the secure store too.
		var stored []string
		for _, key := range sensitiveConfigKeys {
			flag := cmd.Flags().Lookup(strings.TrimPrefix(key, "openai."))
			if flag == nil || !flag.Changed {
				continue
			}
			if err := util.SetCredential(key, flag.Value.String()); err != nil {
				return fmt.Errorf("failed to store credential in secure store: %w", err)
			}
			stored = append(stored, key)
		}

		// Sensitive keys go to secure store, not YAML.
		for _, sensitiveKey := range sensitiveConfigKeys {
			if args[0] == sensitiveKey {
				if err := util.SetCredential(args[0], args[1]); err != nil {
					return fmt.Errorf("failed to store credential in secure store: %w", err)
				}
				// Ensure the key is cleared from YAML.
				viper.Set(args[0], "")
				if err := writeConfig(append(stored, args[0])...); err != nil {
					return err
				}
				color.Green("you can see the config file: %s", viper.ConfigFileUsed())
				return nil
			}
		}

		// Set config value in viper
		if args[0] == "git.exclude_list" {
			viper.Set(args[0], strings.Split(args[1], ","))
		} else {
			viper.Set(args[0], args[1])
		}

		// Write config to file
		if err := writeConfig(stored...); err != nil {
			return err
		}

		// Print success message with config file location
		color.Green("you can see the config file: %s", viper.ConfigFileUsed())
		return nil
	},
}
