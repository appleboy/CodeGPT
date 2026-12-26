package cmd

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/appleboy/CodeGPT/util"

	"github.com/spf13/viper"
	"github.com/zalando/go-keyring"
)

func TestWriteConfig_sensitiveKeys(t *testing.T) {
	viper.Reset()
	t.Cleanup(viper.Reset)
	t.Setenv("OPENLLM_API_KEY", "env-secret")
	t.Setenv("GEMINI_API_KEY", "env-gemini")

	path := filepath.Join(t.TempDir(), "config.yaml")
	initial := "gemini:\n  api_key: file-gemini\nlitellm:\n  api_key: file-litellm\n"
	if err := os.WriteFile(path, []byte(initial), 0o600); err != nil {
		t.Fatal(err)
	}
	viper.SetConfigFile(path)
	viper.SetEnvKeyReplacer(replacer)
	viper.AutomaticEnv()
	if err := viper.ReadInConfig(); err != nil {
		t.Fatal(err)
	}
	// Binding the key, as configSetCmd does, is what exposes the env value.
	if err := viper.BindPFlag(
		"openllm.api_key",
		configSetCmd.Flags().Lookup("openllm.api_key"),
	); err != nil {
		t.Fatal(err)
	}
	viper.Set("openai.provider", "openllm")

	if err := writeConfig("litellm.api_key"); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	got := string(data)
	for _, secret := range []string{"env-secret", "env-gemini", "file-litellm"} {
		if strings.Contains(got, secret) {
			t.Errorf("config file contains %q:\n%s", secret, got)
		}
	}
	// A key not yet migrated must survive, and normal settings must be saved.
	for _, want := range []string{"file-gemini", "provider: openllm"} {
		if !strings.Contains(got, want) {
			t.Errorf("config file lacks %q:\n%s", want, got)
		}
	}
	if viper.GetString("openllm.api_key") != "env-secret" {
		t.Error("the env key must stay usable after writing the config")
	}
}

func TestConfigSet_flagKeyGoesToSecureStore(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	// Replace the OS keyring so tests never read or write real credentials.
	keyring.MockInit()
	viper.Reset()
	t.Cleanup(viper.Reset)

	path := filepath.Join(home, "config.yaml")
	if err := os.WriteFile(path, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	viper.SetConfigFile(path)

	const key = "gemini.api_key"
	flag := configSetCmd.Flags().Lookup(key)
	if err := viper.BindPFlag(key, flag); err != nil {
		t.Fatal(err)
	}
	if err := configSetCmd.Flags().Set(key, "flag-secret"); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = flag.Value.Set("")
		flag.Changed = false
		_ = util.DeleteCredential(key)
	})

	if err := configSetCmd.RunE(configSetCmd, []string{"openai.model", "lite"}); err != nil {
		t.Fatal(err)
	}
	stored, err := util.GetCredential(key)
	if err != nil {
		t.Fatal(err)
	}
	if stored != "flag-secret" {
		t.Errorf("stored credential = %q, want %q", stored, "flag-secret")
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if got := string(data); strings.Contains(got, "flag-secret") ||
		!strings.Contains(got, "model: lite") {
		t.Errorf("unexpected config file:\n%s", got)
	}
}
