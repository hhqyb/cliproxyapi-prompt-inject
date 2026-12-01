package inject

import (
	"crypto/subtle"
	"fmt"
	"net/http"
	"strings"
)

// Injection modes.
const (
	ModePrepend = "prepend"
	ModeAppend  = "append"
	ModeReplace = "replace"
)

// Canonical protocol names used by rule matching.
const (
	ProtocolOpenAI    = "openai"
	ProtocolResponses = "responses"
	ProtocolClaude    = "claude"
	ProtocolGemini    = "gemini"
)

// Config is the plugin configuration parsed from plugins.configs.<pluginID>.
// The host adds enabled/priority keys; unknown keys are ignored by yaml.v3.
type Config struct {
	Prompt        string   `yaml:"prompt"`
	Mode          string   `yaml:"mode"`
	Protocols     []string `yaml:"protocols"`
	Models        []string `yaml:"models"`
	ExcludeModels []string `yaml:"exclude_models"`
	APIKeys       []string `yaml:"api_keys"`
	Marker        string   `yaml:"marker"`
	Dedupe        *bool    `yaml:"dedupe"`
	Rules         []Rule   `yaml:"rules"`
}

// Rule is one prompt injection rule. The top-level Config fields form the
// default rule; entries in Rules are evaluated first and the first match wins.
type Rule struct {
	Prompt        string   `yaml:"prompt"`
	Mode          string   `yaml:"mode"`
	Protocols     []string `yaml:"protocols"`
	Models        []string `yaml:"models"`
	ExcludeModels []string `yaml:"exclude_models"`
	APIKeys       []string `yaml:"api_keys"`
}

// Input describes one interception request.
type Input struct {
	Format         string
	Model          string
	RequestedModel string
	Headers        http.Header
}

// Normalize validates the configuration and fills defaults.
func (c *Config) Normalize() error {
	if c == nil {
		return nil
	}
	c.Prompt = strings.TrimSpace(c.Prompt)
	if c.Dedupe == nil {
		enabled := true
		c.Dedupe = &enabled
	}
	if errMode := validateMode(c.Mode); errMode != nil {
		return errMode
	}
	c.Mode = normalizeMode(c.Mode)
	protocols, errProtocols := normalizeProtocols(c.Protocols)
	if errProtocols != nil {
		return errProtocols
	}
	c.Protocols = protocols
	c.Models = normalizePatterns(c.Models)
	c.ExcludeModels = normalizePatterns(c.ExcludeModels)
	c.APIKeys = normalizeAPIKeys(c.APIKeys)
	c.Marker = strings.TrimSpace(c.Marker)
	for index := range c.Rules {
		rule := &c.Rules[index]
		rule.Prompt = strings.TrimSpace(rule.Prompt)
		if errMode := validateMode(rule.Mode); errMode != nil {
			return fmt.Errorf("rules[%d]: %w", index, errMode)
		}
		rule.Mode = normalizeMode(rule.Mode)
		protocols, errRuleProtocols := normalizeProtocols(rule.Protocols)
		if errRuleProtocols != nil {
			return fmt.Errorf("rules[%d]: %w", index, errRuleProtocols)
		}
		rule.Protocols = protocols
		rule.Models = normalizePatterns(rule.Models)
		rule.ExcludeModels = normalizePatterns(rule.ExcludeModels)
		rule.APIKeys = normalizeAPIKeys(rule.APIKeys)
	}
	return nil
}

// DedupeEnabled reports whether duplicate injection should be skipped.
func (c *Config) DedupeEnabled() bool {
	if c == nil || c.Dedupe == nil {
		return true
	}
	return *c.Dedupe
}

// Select returns the first matching rule for the request.
func (c *Config) Select(in Input) (Rule, bool) {
	if c == nil {
		return Rule{}, false
	}
	for _, rule := range c.Rules {
		if rule.Prompt == "" || !rule.matches(in) {
			continue
		}
		return rule, true
	}
	if c.Prompt == "" {
		return Rule{}, false
	}
	def := Rule{
		Prompt:        c.Prompt,
		Mode:          c.Mode,
		Protocols:     c.Protocols,
		Models:        c.Models,
		ExcludeModels: c.ExcludeModels,
		APIKeys:       c.APIKeys,
	}
	if !def.matches(in) {
		return Rule{}, false
	}
	return def, true
}

func (r Rule) matches(in Input) bool {
	if len(r.Protocols) > 0 {
		actual := canonicalProtocol(in.Format)
		matched := false
		for _, protocol := range r.Protocols {
			if actual == protocol {
				matched = true
				break
			}
		}
		if !matched {
			return false
		}
	}
	if len(r.Models) > 0 {
		matched := false
		for _, pattern := range r.Models {
			if wildcardMatch(pattern, in.Model) || wildcardMatch(pattern, in.RequestedModel) {
				matched = true
				break
			}
		}
		if !matched {
			return false
		}
	}
	for _, pattern := range r.ExcludeModels {
		if wildcardMatch(pattern, in.Model) || wildcardMatch(pattern, in.RequestedModel) {
			return false
		}
	}
	if len(r.APIKeys) > 0 {
		key := ClientAPIKey(in.Headers)
		if key == "" {
			return false
		}
		matched := false
		for _, candidate := range r.APIKeys {
			if subtle.ConstantTimeCompare([]byte(candidate), []byte(key)) == 1 {
				matched = true
				break
			}
		}
		if !matched {
			return false
		}
	}
	return true
}

// ClientAPIKey extracts the downstream client key from common headers.
func ClientAPIKey(headers http.Header) string {
	if headers == nil {
		return ""
	}
	authorization := strings.TrimSpace(headers.Get("Authorization"))
	if authorization != "" {
		fields := strings.Fields(authorization)
		if len(fields) == 2 && strings.EqualFold(fields[0], "Bearer") {
			return strings.TrimSpace(fields[1])
		}
		if len(fields) == 1 {
			return fields[0]
		}
	}
	if key := strings.TrimSpace(headers.Get("x-api-key")); key != "" {
		return key
	}
	if key := strings.TrimSpace(headers.Get("x-goog-api-key")); key != "" {
		return key
	}
	return ""
}

func validateMode(mode string) error {
	switch strings.ToLower(strings.TrimSpace(mode)) {
	case "", ModePrepend, ModeAppend, ModeReplace:
		return nil
	default:
		return fmt.Errorf("mode must be prepend, append, or replace")
	}
}

func normalizeMode(mode string) string {
	switch strings.ToLower(strings.TrimSpace(mode)) {
	case ModeAppend:
		return ModeAppend
	case ModeReplace:
		return ModeReplace
	default:
		return ModePrepend
	}
}

func normalizeProtocols(protocols []string) ([]string, error) {
	if len(protocols) == 0 {
		return nil, nil
	}
	out := make([]string, 0, len(protocols))
	for _, protocol := range protocols {
		canonical, ok := normalizeProtocol(protocol)
		if !ok {
			return nil, fmt.Errorf("unsupported protocol %q", strings.TrimSpace(protocol))
		}
		out = append(out, canonical)
	}
	return out, nil
}

func normalizeProtocol(protocol string) (string, bool) {
	switch strings.ToLower(strings.TrimSpace(protocol)) {
	case ProtocolOpenAI, "chat", "chat-completions":
		return ProtocolOpenAI, true
	case ProtocolResponses, "response", "openai-response", "openai-responses", "codex":
		return ProtocolResponses, true
	case ProtocolClaude, "anthropic", "messages":
		return ProtocolClaude, true
	case ProtocolGemini, "generate-content", "google":
		return ProtocolGemini, true
	default:
		return "", false
	}
}

func canonicalProtocol(format string) string {
	canonical, ok := normalizeProtocol(format)
	if !ok {
		return strings.ToLower(strings.TrimSpace(format))
	}
	return canonical
}

func normalizePatterns(patterns []string) []string {
	if len(patterns) == 0 {
		return nil
	}
	out := make([]string, 0, len(patterns))
	for _, pattern := range patterns {
		if trimmed := strings.TrimSpace(pattern); trimmed != "" {
			out = append(out, trimmed)
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

func normalizeAPIKeys(keys []string) []string {
	if len(keys) == 0 {
		return nil
	}
	out := make([]string, 0, len(keys))
	for _, key := range keys {
		if trimmed := strings.TrimSpace(key); trimmed != "" {
			out = append(out, trimmed)
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

// wildcardMatch matches value against a case-insensitive pattern where '*'
// matches any sequence and '?' matches one byte.
func wildcardMatch(pattern, value string) bool {
	pattern = strings.ToLower(strings.TrimSpace(pattern))
	value = strings.ToLower(value)
	if pattern == "" {
		return value == ""
	}
	p, v := 0, 0
	starP, starV := -1, 0
	for v < len(value) {
		switch {
		case p < len(pattern) && (pattern[p] == '?' || pattern[p] == value[v]):
			p++
			v++
		case p < len(pattern) && pattern[p] == '*':
			starP = p
			starV = v + 1
			p++
		case starP >= 0:
			p = starP + 1
			v = starV
			starV++
		default:
			return false
		}
	}
	for p < len(pattern) && pattern[p] == '*' {
		p++
	}
	return p == len(pattern)
}
