package config_test

import (
	"testing"

	"github.com/albertocavalcante/garf/pkg/core/config"
	"github.com/stretchr/testify/require"
)

func TestRegistryURLSchemeIsNotPrefixedTwice(t *testing.T) {
	creds, err := config.NewCredentialsResolver().ResolveCredentials(&config.RegistryConfig{
		URL: "HTTPS://registry.example.test", User: "invented", Password: "invented",
	}, &config.JFrogConfig{})
	require.NoError(t, err)
	require.Equal(t, "HTTPS://registry.example.test", creds.URL)
}
