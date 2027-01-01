package config

import (
	"errors"
	"fmt"
	"net/url"
	"strings"

	"github.com/albertocavalcante/garf/pkg/core"
	"github.com/spf13/viper"
)

const defaultConcurrent = 4

// RegistryCredentials holds registry authentication information.
type RegistryCredentials struct {
	URL      string
	User     string
	Password string
	Type     string
}

// Builder provides a fluent interface for building configuration.
type Builder struct {
	config   *Config
	err      error
	vipers   map[string]*viper.Viper
	registry *RegistryCredentials
}

// NewBuilder creates a new configuration builder.
func NewBuilder() *Builder {
	return &Builder{
		config: &Config{
			LogLevel:   "info",
			Concurrent: defaultConcurrent,
		},
		vipers: make(map[string]*viper.Viper),
	}
}

// WithViper sets a viper instance for the given prefix.
func (b *Builder) WithViper(prefix string, v *viper.Viper) *Builder {
	if b.err != nil {
		return b
	}

	b.vipers[prefix] = v

	return b
}

// WithSource sets the source configuration.
func (b *Builder) WithSource(sourceURL, sourcePathStrip string) *Builder {
	if b.err != nil {
		return b
	}

	b.config.Source = SourceConfig{
		Type: core.DetectSourceType(sourceURL, sourcePathStrip),
		URL:  sourceURL,
	}

	return b
}

// WithDestination sets the destination configuration.
func (b *Builder) WithDestination(destPath, sourcePathStrip string) *Builder {
	if b.err != nil {
		return b
	}

	if b.registry == nil {
		b.err = fmt.Errorf("registry credentials must be set before destination")

		return b
	}

	b.config.Destination = DestinationConfig{
		Type:            b.registry.Type,
		URL:             b.registry.URL,
		User:            b.registry.User,
		Password:        b.registry.Password,
		DestPath:        destPath,
		SourcePathStrip: sourcePathStrip,
	}

	return b
}

// WithRegistryCredentials sets registry credentials.
func (b *Builder) WithRegistryCredentials(creds *RegistryCredentials) *Builder {
	if b.err != nil {
		return b
	}

	b.registry = creds

	return b
}

// Build validates and returns the configuration.
func (b *Builder) Build() (*Config, error) {
	if b.err != nil {
		return nil, b.err
	}

	if err := b.config.Validate(); err != nil {
		return nil, fmt.Errorf("invalid configuration: %w", err)
	}

	return b.config, nil
}

// RegistryConfig holds registry configuration parameters.
type RegistryConfig struct {
	URL              string
	User             string
	Password         string
	Type             string
	PasswordFromStdin bool
}

// JFrogConfig holds JFrog configuration parameters.
type JFrogConfig struct {
	URL              string
	User             string
	Password         string
	PasswordFromStdin bool
}

// CredentialsResolver handles credential resolution from various sources.
type CredentialsResolver struct {
	jfrogViper    *viper.Viper
	registryViper *viper.Viper
}

// NewCredentialsResolver creates a new credentials resolver.
func NewCredentialsResolver() *CredentialsResolver {
	jfrogViper := viper.New()
	jfrogViper.SetEnvPrefix("JFROG")
	jfrogViper.AutomaticEnv()

	registryViper := viper.New()
	registryViper.SetEnvPrefix("REGISTRY")
	registryViper.AutomaticEnv()

	return &CredentialsResolver{
		jfrogViper:    jfrogViper,
		registryViper: registryViper,
	}
}

// ResolveCredentials resolves registry credentials from flags and environment.
func (r *CredentialsResolver) ResolveCredentials(registryConfig *RegistryConfig, jfrogConfig *JFrogConfig) (*RegistryCredentials, error) {
	// Check if registry config is being used
	if r.isRegistryConfigProvided(registryConfig) {
		return r.resolveRegistryCredentials(registryConfig)
	}

	// Fall back to JFrog credentials
	return r.resolveJFrogCredentials(jfrogConfig)
}

func (r *CredentialsResolver) isRegistryConfigProvided(config *RegistryConfig) bool {
	flagsSet := config.URL != "" || config.User != "" || config.Password != "" ||
		config.PasswordFromStdin ||
		// "jfrog" is the default of --registry-type, so on its own it must not
		// hide the JFrog-specific flags and environment variables.
		(config.Type != "" && !strings.EqualFold(config.Type, core.RegistryTypeJFrog))

	envSet := r.registryViper.GetString("URL") != "" ||
		r.registryViper.GetString("USER") != "" ||
		r.registryViper.GetString("PASSWORD") != ""

	return flagsSet || envSet
}

func (r *CredentialsResolver) resolveRegistryCredentials(config *RegistryConfig) (*RegistryCredentials, error) {
	creds := &RegistryCredentials{
		URL:  r.getStringValue(config.URL, r.registryViper.GetString("URL")),
		User: r.getStringValue(config.User, r.registryViper.GetString("USER")),
		Type: r.getStringValue(config.Type, "jfrog"), // Default to jfrog for backward compatibility
	}

	if config.PasswordFromStdin {
		// This would need to be handled by the caller since it requires IO
		creds.Password = config.Password // Will be set by caller
	} else {
		creds.Password = r.getStringValue(config.Password, r.registryViper.GetString("PASSWORD"))
	}

	// Normalize URL
	creds.URL = r.normalizeURL(creds.URL)

	// No credentials come with this error: callers fill in missing ones and go on.
	if err := r.checkHost(creds.URL); err != nil {
		return nil, err
	}

	return creds, r.validateRegistryCredentials(creds)
}

func (r *CredentialsResolver) resolveJFrogCredentials(config *JFrogConfig) (*RegistryCredentials, error) {
	envURL := r.jfrogViper.GetString("URL")
	envUser := r.jfrogViper.GetString("USER")
	envPassword := r.jfrogViper.GetString("PASSWORD")

	// JFROG_USER and JFROG_PASSWORD belong to JFROG_URL: do not take them to
	// another address named by --jfrog-url.
	if config.URL != "" && envURL != "" && !r.sameOrigin(envURL, config.URL) {
		envUser, envPassword = "", ""
	}

	creds := &RegistryCredentials{
		URL:  r.getStringValue(config.URL, envURL),
		User: r.getStringValue(config.User, envUser),
		Type: "jfrog",
	}

	if config.PasswordFromStdin {
		// This would need to be handled by the caller since it requires IO
		creds.Password = config.Password // Will be set by caller
	} else {
		creds.Password = r.getStringValue(config.Password, envPassword)
	}

	// Normalize URL
	creds.URL = r.normalizeURL(creds.URL)

	// No credentials come with this error: callers fill in missing ones and go on.
	if err := r.checkHost(creds.URL); err != nil {
		return nil, err
	}

	return creds, r.validateJFrogCredentials(creds)
}

// sameOrigin reports whether two registry URLs name the same scheme, host and port.
func (r *CredentialsResolver) sameOrigin(a, b string) bool {
	first, err := url.Parse(r.normalizeURL(a))
	if err != nil {
		return false
	}

	second, err := url.Parse(r.normalizeURL(b))

	return err == nil && core.SameOrigin(first, second)
}

func (r *CredentialsResolver) getStringValue(flag, env string) string {
	if flag != "" {
		return flag
	}

	return env
}

func (r *CredentialsResolver) normalizeURL(url string) string {
	if url == "" {
		return url
	}

	// A scheme is kept however it is written: "HTTPS://host" must not become a
	// request to a host called "HTTPS".
	if strings.Contains(url, "://") {
		return url
	}

	// Add scheme if missing
	if !strings.HasPrefix(url, "http://") && !strings.HasPrefix(url, "https://") {
		return "http://" + url
	}

	return url
}

// checkHost rejects a mistyped scheme such as "https:/host", which the default
// scheme would turn into a plain HTTP request to a host called "https".
func (r *CredentialsResolver) checkHost(registryURL string) error {
	parsed, err := url.Parse(registryURL)
	if err == nil && (strings.EqualFold(parsed.Hostname(), "http") || strings.EqualFold(parsed.Hostname(), "https")) {
		// The URL may hold a password, so the error does not quote it.
		return errors.New("the registry URL has a mistyped scheme")
	}

	return nil
}

func (r *CredentialsResolver) validateRegistryCredentials(creds *RegistryCredentials) error {
	missing := []string{}

	if creds.URL == "" {
		missing = append(missing, "--registry-url or REGISTRY_URL")
	}

	if creds.User == "" {
		missing = append(missing, "--registry-user or REGISTRY_USER")
	}

	if creds.Password == "" {
		missing = append(missing, "--registry-password, --registry-password-stdin, or REGISTRY_PASSWORD")
	}

	if len(missing) > 0 {
		return fmt.Errorf("missing registry credentials: %s", strings.Join(missing, ", "))
	}

	return nil
}

func (r *CredentialsResolver) validateJFrogCredentials(creds *RegistryCredentials) error {
	if creds.URL == "" {
		return fmt.Errorf("JFrog URL is required")
	}

	if creds.User == "" {
		return fmt.Errorf("JFrog user is required")
	}

	if creds.Password == "" {
		return fmt.Errorf("JFrog password is required")
	}

	return nil
}
