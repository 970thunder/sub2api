package config

import (
	"testing"

	"github.com/spf13/viper"
	"github.com/stretchr/testify/require"
)

func TestModelTTFTGroupsEnv(t *testing.T) {
	viper.Reset()
	t.Cleanup(viper.Reset)
	t.Setenv("DATA_DIR", t.TempDir())
	t.Setenv("GATEWAY_OPENAI_MODEL_TTFT_GROUPS", "10,46")
	cfg, err := LoadForBootstrap()
	require.NoError(t, err)
	require.Equal(t, "10,46", cfg.Gateway.OpenAIModelTTFTGroups)
}
