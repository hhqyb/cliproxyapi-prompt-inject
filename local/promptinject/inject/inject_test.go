package inject

import (
	"net/http"
	"strings"
	"testing"

	json "github.com/MoeForge/moego/json"
)

const (
	sentinelPrompt = "SENTINEL_SYSTEM_PROMPT"
	baseSystem     = "base system prompt"
)

func testOptions(format string) Options {
	return Options{Format: format, Dedupe: true}
}

func applyString(t *testing.T, body string, rule Rule, opts Options) (string, bool) {
	t.Helper()
	out, changed := Apply([]byte(body), rule, opts)
	return string(out), changed
}

type chatTestMessage struct {
	Role    string          `json:"role"`
	Content json.RawMessage `json:"content"`
}

func chatMessages(t *testing.T, body string) []chatTestMessage {
	t.Helper()
	var root struct {
		Messages []chatTestMessage `json:"messages"`
	}
	if errUnmarshal := json.Unmarshal([]byte(body), &root); errUnmarshal != nil {
		t.Fatalf("unmarshal chat body: %v; body=%s", errUnmarshal, body)
	}
	return root.Messages
}

func decodeString(t *testing.T, raw json.RawMessage) string {
	t.Helper()
	var value string
	if errUnmarshal := json.Unmarshal(raw, &value); errUnmarshal != nil {
		t.Fatalf("unmarshal string: %v; raw=%s", errUnmarshal, raw)
	}
	return value
}

func TestOpenAIChatPrepend(t *testing.T) {
	body := `{"model":"gpt-4o","messages":[{"role":"user","content":"hi"}]}`
	out, changed := applyString(t, body, Rule{Prompt: sentinelPrompt, Mode: ModePrepend}, testOptions("openai"))
	if !changed {
		t.Fatal("changed = false, want true")
	}
	messages := chatMessages(t, out)
	if len(messages) != 2 {
		t.Fatalf("messages = %d, want 2; body=%s", len(messages), out)
	}
	if messages[0].Role != "system" || decodeString(t, messages[0].Content) != sentinelPrompt {
		t.Fatalf("messages[0] = %+v, want injected system prompt", messages[0])
	}
	if messages[1].Role != "user" {
		t.Fatalf("messages[1].role = %q, want user", messages[1].Role)
	}
}

func TestOpenAIChatPrependKeepsExistingSystem(t *testing.T) {
	body := `{"model":"gpt-4o","messages":[{"role":"system","content":"` + baseSystem + `"},{"role":"user","content":"hi"}]}`
	out, changed := applyString(t, body, Rule{Prompt: sentinelPrompt, Mode: ModePrepend}, testOptions("openai"))
	if !changed {
		t.Fatal("changed = false, want true")
	}
	messages := chatMessages(t, out)
	if len(messages) != 3 {
		t.Fatalf("messages = %d, want 3; body=%s", len(messages), out)
	}
	if decodeString(t, messages[0].Content) != sentinelPrompt {
		t.Fatalf("messages[0].content = %q, want injected prompt", decodeString(t, messages[0].Content))
	}
	if decodeString(t, messages[1].Content) != baseSystem {
		t.Fatalf("messages[1].content = %q, want existing system prompt", decodeString(t, messages[1].Content))
	}
}

func TestOpenAIChatAppend(t *testing.T) {
	body := `{"model":"gpt-4o","messages":[{"role":"system","content":"` + baseSystem + `"},{"role":"user","content":"hi"}]}`
	out, changed := applyString(t, body, Rule{Prompt: sentinelPrompt, Mode: ModeAppend}, testOptions("openai"))
	if !changed {
		t.Fatal("changed = false, want true")
	}
	messages := chatMessages(t, out)
	if len(messages) != 2 {
		t.Fatalf("messages = %d, want 2", len(messages))
	}
	want := baseSystem + "\n\n" + sentinelPrompt
	if got := decodeString(t, messages[0].Content); got != want {
		t.Fatalf("messages[0].content = %q, want %q", got, want)
	}
}

func TestOpenAIChatAppendContentParts(t *testing.T) {
	body := `{"model":"gpt-4o","messages":[{"role":"system","content":[{"type":"text","text":"` + baseSystem + `"}]},{"role":"user","content":"hi"}]}`
	out, changed := applyString(t, body, Rule{Prompt: sentinelPrompt, Mode: ModeAppend}, testOptions("openai"))
	if !changed {
		t.Fatal("changed = false, want true")
	}
	messages := chatMessages(t, out)
	var parts []struct {
		Type string `json:"type"`
		Text string `json:"text"`
	}
	if errUnmarshal := json.Unmarshal(messages[0].Content, &parts); errUnmarshal != nil {
		t.Fatalf("unmarshal content parts: %v", errUnmarshal)
	}
	if len(parts) != 2 || parts[0].Text != baseSystem || parts[1].Text != sentinelPrompt {
		t.Fatalf("parts = %+v, want existing and injected text", parts)
	}
}

func TestOpenAIChatReplace(t *testing.T) {
	body := `{"model":"gpt-4o","messages":[{"role":"system","content":"` + baseSystem + `"},{"role":"user","content":"hi"}]}`
	out, changed := applyString(t, body, Rule{Prompt: sentinelPrompt, Mode: ModeReplace}, testOptions("openai"))
	if !changed {
		t.Fatal("changed = false, want true")
	}
	messages := chatMessages(t, out)
	if got := decodeString(t, messages[0].Content); got != sentinelPrompt {
		t.Fatalf("messages[0].content = %q, want %q", got, sentinelPrompt)
	}
}

func TestOpenAIChatDedupe(t *testing.T) {
	body := `{"model":"gpt-4o","messages":[{"role":"user","content":"hi"}]}`
	rule := Rule{Prompt: sentinelPrompt, Mode: ModePrepend}
	first, changed := applyString(t, body, rule, testOptions("openai"))
	if !changed {
		t.Fatal("first apply changed = false, want true")
	}
	second, changed := applyString(t, first, rule, testOptions("openai"))
	if changed {
		t.Fatalf("second apply changed = true, want false; body=%s", second)
	}
	if second != first {
		t.Fatalf("second apply modified body")
	}
}

func TestOpenAIChatUnsupportedBodies(t *testing.T) {
	cases := []string{
		`not json`,
		`{"model":"gpt-4o"}`,
		`{"model":"gpt-4o","messages":"nope"}`,
	}
	for _, body := range cases {
		out, changed := applyString(t, body, Rule{Prompt: sentinelPrompt, Mode: ModePrepend}, testOptions("openai"))
		if changed || out != body {
			t.Fatalf("body %q changed=%v out=%q, want untouched", body, changed, out)
		}
	}
}

func responsesInstructions(t *testing.T, body string) (string, bool) {
	t.Helper()
	var root map[string]json.RawMessage
	if errUnmarshal := json.Unmarshal([]byte(body), &root); errUnmarshal != nil {
		t.Fatalf("unmarshal responses body: %v", errUnmarshal)
	}
	raw, exists := root["instructions"]
	if !exists {
		return "", false
	}
	return decodeString(t, raw), true
}

func TestResponsesModes(t *testing.T) {
	base := `{"model":"gpt-5","input":"hi"}`
	cases := []struct {
		name   string
		body   string
		mode   string
		expect string
	}{
		{name: "prepend missing", body: base, mode: ModePrepend, expect: sentinelPrompt},
		{name: "append missing", body: base, mode: ModeAppend, expect: sentinelPrompt},
		{name: "replace missing", body: base, mode: ModeReplace, expect: sentinelPrompt},
		{name: "prepend existing", body: `{"model":"gpt-5","instructions":"` + baseSystem + `"}`, mode: ModePrepend, expect: sentinelPrompt + "\n\n" + baseSystem},
		{name: "append existing", body: `{"model":"gpt-5","instructions":"` + baseSystem + `"}`, mode: ModeAppend, expect: baseSystem + "\n\n" + sentinelPrompt},
		{name: "replace existing", body: `{"model":"gpt-5","instructions":"` + baseSystem + `"}`, mode: ModeReplace, expect: sentinelPrompt},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			out, changed := applyString(t, testCase.body, Rule{Prompt: sentinelPrompt, Mode: testCase.mode}, testOptions("openai-response"))
			if !changed {
				t.Fatal("changed = false, want true")
			}
			got, exists := responsesInstructions(t, out)
			if !exists || got != testCase.expect {
				t.Fatalf("instructions = %q exists=%v, want %q", got, exists, testCase.expect)
			}
		})
	}
}

func TestResponsesNonStringUnchanged(t *testing.T) {
	body := `{"model":"gpt-5","instructions":["x"]}`
	out, changed := applyString(t, body, Rule{Prompt: sentinelPrompt, Mode: ModeAppend}, testOptions("openai-response"))
	if changed || out != body {
		t.Fatalf("changed=%v out=%q, want untouched", changed, out)
	}
	out, changed = applyString(t, body, Rule{Prompt: sentinelPrompt, Mode: ModeReplace}, testOptions("openai-response"))
	if !changed {
		t.Fatal("replace changed = false, want true")
	}
	got, _ := responsesInstructions(t, out)
	if got != sentinelPrompt {
		t.Fatalf("instructions = %q, want %q", got, sentinelPrompt)
	}
}

func claudeSystemParts(t *testing.T, body string) []struct {
	Type string `json:"type"`
	Text string `json:"text"`
} {
	t.Helper()
	var root map[string]json.RawMessage
	if errUnmarshal := json.Unmarshal([]byte(body), &root); errUnmarshal != nil {
		t.Fatalf("unmarshal claude body: %v", errUnmarshal)
	}
	raw, exists := root["system"]
	if !exists {
		t.Fatalf("system missing; body=%s", body)
	}
	var parts []struct {
		Type string `json:"type"`
		Text string `json:"text"`
	}
	if errUnmarshal := json.Unmarshal(raw, &parts); errUnmarshal != nil {
		t.Fatalf("unmarshal system array: %v", errUnmarshal)
	}
	return parts
}

func claudeSystemText(t *testing.T, body string) string {
	t.Helper()
	var root map[string]json.RawMessage
	if errUnmarshal := json.Unmarshal([]byte(body), &root); errUnmarshal != nil {
		t.Fatalf("unmarshal claude body: %v", errUnmarshal)
	}
	return decodeString(t, root["system"])
}

func TestClaudeStringModes(t *testing.T) {
	body := `{"model":"claude-sonnet-4-5","system":"` + baseSystem + `","messages":[{"role":"user","content":"hi"}]}`
	cases := []struct {
		mode   string
		expect string
	}{
		{mode: ModePrepend, expect: sentinelPrompt + "\n\n" + baseSystem},
		{mode: ModeAppend, expect: baseSystem + "\n\n" + sentinelPrompt},
		{mode: ModeReplace, expect: sentinelPrompt},
	}
	for _, testCase := range cases {
		out, changed := applyString(t, body, Rule{Prompt: sentinelPrompt, Mode: testCase.mode}, testOptions("claude"))
		if !changed {
			t.Fatalf("mode %s changed = false", testCase.mode)
		}
		if got := claudeSystemText(t, out); got != testCase.expect {
			t.Fatalf("mode %s system = %q, want %q", testCase.mode, got, testCase.expect)
		}
	}
}

func TestClaudeArrayModes(t *testing.T) {
	body := `{"model":"claude-sonnet-4-5","system":[{"type":"text","text":"` + baseSystem + `"}],"messages":[{"role":"user","content":"hi"}]}`

	out, changed := applyString(t, body, Rule{Prompt: sentinelPrompt, Mode: ModePrepend}, testOptions("claude"))
	if !changed {
		t.Fatal("prepend changed = false")
	}
	parts := claudeSystemParts(t, out)
	if len(parts) != 2 || parts[0].Text != sentinelPrompt || parts[1].Text != baseSystem {
		t.Fatalf("prepend parts = %+v", parts)
	}

	out, changed = applyString(t, body, Rule{Prompt: sentinelPrompt, Mode: ModeAppend}, testOptions("claude"))
	if !changed {
		t.Fatal("append changed = false")
	}
	parts = claudeSystemParts(t, out)
	if len(parts) != 2 || parts[0].Text != baseSystem || parts[1].Text != sentinelPrompt {
		t.Fatalf("append parts = %+v", parts)
	}

	out, changed = applyString(t, body, Rule{Prompt: sentinelPrompt, Mode: ModeReplace}, testOptions("claude"))
	if !changed {
		t.Fatal("replace changed = false")
	}
	if got := claudeSystemText(t, out); got != sentinelPrompt {
		t.Fatalf("replace system = %q, want %q", got, sentinelPrompt)
	}
}

func TestClaudeMissingSystem(t *testing.T) {
	body := `{"model":"claude-sonnet-4-5","messages":[{"role":"user","content":"hi"}]}`
	out, changed := applyString(t, body, Rule{Prompt: sentinelPrompt, Mode: ModeAppend}, testOptions("claude"))
	if !changed {
		t.Fatal("changed = false, want true")
	}
	if got := claudeSystemText(t, out); got != sentinelPrompt {
		t.Fatalf("system = %q, want %q", got, sentinelPrompt)
	}
}

func TestClaudeDedupe(t *testing.T) {
	body := `{"model":"claude-sonnet-4-5","system":"` + sentinelPrompt + `","messages":[]}`
	out, changed := applyString(t, body, Rule{Prompt: sentinelPrompt, Mode: ModePrepend}, testOptions("claude"))
	if changed || out != body {
		t.Fatalf("changed=%v, want untouched", changed)
	}
}

type geminiSystem struct {
	Parts []struct {
		Text string `json:"text"`
	} `json:"parts"`
}

func geminiSystemValue(t *testing.T, body, key string) geminiSystem {
	t.Helper()
	var root map[string]json.RawMessage
	if errUnmarshal := json.Unmarshal([]byte(body), &root); errUnmarshal != nil {
		t.Fatalf("unmarshal gemini body: %v", errUnmarshal)
	}
	raw, exists := root[key]
	if !exists {
		t.Fatalf("%s missing; body=%s", key, body)
	}
	var system geminiSystem
	if errUnmarshal := json.Unmarshal(raw, &system); errUnmarshal != nil {
		t.Fatalf("unmarshal %s: %v", key, errUnmarshal)
	}
	return system
}

func TestGeminiModes(t *testing.T) {
	body := `{"contents":[{"role":"user","parts":[{"text":"hi"}]}]}`

	out, changed := applyString(t, body, Rule{Prompt: sentinelPrompt, Mode: ModePrepend}, testOptions("gemini"))
	if !changed {
		t.Fatal("prepend changed = false")
	}
	system := geminiSystemValue(t, out, "systemInstruction")
	if len(system.Parts) != 1 || system.Parts[0].Text != sentinelPrompt {
		t.Fatalf("prepend parts = %+v", system.Parts)
	}

	withParts := `{"systemInstruction":{"parts":[{"text":"` + baseSystem + `"}]},"contents":[]}`
	out, changed = applyString(t, withParts, Rule{Prompt: sentinelPrompt, Mode: ModeAppend}, testOptions("gemini"))
	if !changed {
		t.Fatal("append changed = false")
	}
	system = geminiSystemValue(t, out, "systemInstruction")
	if len(system.Parts) != 2 || system.Parts[0].Text != baseSystem || system.Parts[1].Text != sentinelPrompt {
		t.Fatalf("append parts = %+v", system.Parts)
	}

	out, changed = applyString(t, withParts, Rule{Prompt: sentinelPrompt, Mode: ModeReplace}, testOptions("gemini"))
	if !changed {
		t.Fatal("replace changed = false")
	}
	system = geminiSystemValue(t, out, "systemInstruction")
	if len(system.Parts) != 1 || system.Parts[0].Text != sentinelPrompt {
		t.Fatalf("replace parts = %+v", system.Parts)
	}
}

func TestGeminiSnakeCase(t *testing.T) {
	body := `{"system_instruction":"` + baseSystem + `","contents":[]}`
	out, changed := applyString(t, body, Rule{Prompt: sentinelPrompt, Mode: ModeAppend}, testOptions("gemini"))
	if !changed {
		t.Fatal("changed = false")
	}
	system := geminiSystemValue(t, out, "system_instruction")
	if len(system.Parts) != 2 || system.Parts[0].Text != baseSystem || system.Parts[1].Text != sentinelPrompt {
		t.Fatalf("parts = %+v", system.Parts)
	}
	var root map[string]json.RawMessage
	if errUnmarshal := json.Unmarshal([]byte(out), &root); errUnmarshal != nil {
		t.Fatalf("unmarshal output: %v", errUnmarshal)
	}
	if _, exists := root["systemInstruction"]; exists {
		t.Fatal("systemInstruction unexpectedly added")
	}
}

func TestGeminiReplaceDoesNotKeepExistingParts(t *testing.T) {
	body := `{"systemInstruction":{"parts":[{"text":"` + baseSystem + `"}]},"contents":[]}`
	out, changed := applyString(t, body, Rule{Prompt: sentinelPrompt, Mode: ModeReplace}, testOptions("gemini"))
	if !changed {
		t.Fatal("changed = false")
	}
	system := geminiSystemValue(t, out, "systemInstruction")
	if len(system.Parts) != 1 || system.Parts[0].Text != sentinelPrompt {
		t.Fatalf("parts = %+v, want only injected prompt", system.Parts)
	}
}

func TestUnsupportedFormatUntouched(t *testing.T) {
	body := `{"messages":[{"role":"user","content":"hi"}]}`
	for _, format := range []string{"interactions", "antigravity", ""} {
		out, changed := applyString(t, body, Rule{Prompt: sentinelPrompt, Mode: ModePrepend}, testOptions(format))
		if changed || out != body {
			t.Fatalf("format %q changed=%v, want untouched", format, changed)
		}
	}
}

func TestConfigSelectRules(t *testing.T) {
	config := Config{
		Prompt:    "default prompt",
		Mode:      ModeAppend,
		Models:    []string{"gpt-*"},
		Protocols: []string{"openai"},
		Rules: []Rule{
			{Prompt: "opus prompt", Mode: ModePrepend, Models: []string{"claude-opus-*"}},
			{Prompt: "keyed prompt", APIKeys: []string{"client-key"}},
		},
	}
	if errNormalize := config.Normalize(); errNormalize != nil {
		t.Fatalf("Normalize() error = %v", errNormalize)
	}

	selected, matched := config.Select(Input{Format: "openai", Model: "gpt-4o"})
	if !matched || selected.Prompt != "default prompt" || selected.Mode != ModeAppend {
		t.Fatalf("default selection = %+v matched=%v", selected, matched)
	}

	selected, matched = config.Select(Input{Format: "claude", Model: "claude-opus-4-5"})
	if !matched || selected.Prompt != "opus prompt" {
		t.Fatalf("opus selection = %+v matched=%v", selected, matched)
	}

	headers := http.Header{"Authorization": []string{"Bearer client-key"}}
	selected, matched = config.Select(Input{Format: "claude", Model: "claude-sonnet-4-5", Headers: headers})
	if !matched || selected.Prompt != "keyed prompt" {
		t.Fatalf("api key selection = %+v matched=%v", selected, matched)
	}

	if _, matched = config.Select(Input{Format: "gemini", Model: "gemini-2.5-pro"}); matched {
		t.Fatal("unexpected match for gemini model")
	}
}

func TestConfigSelectResponsesAlias(t *testing.T) {
	config := Config{Prompt: "prompt", Protocols: []string{"responses"}}
	if errNormalize := config.Normalize(); errNormalize != nil {
		t.Fatalf("Normalize() error = %v", errNormalize)
	}
	for _, format := range []string{"openai-response", "codex", "responses"} {
		if _, matched := config.Select(Input{Format: format, Model: "gpt-5"}); !matched {
			t.Fatalf("format %q did not match responses alias", format)
		}
	}
	if _, matched := config.Select(Input{Format: "openai", Model: "gpt-5"}); matched {
		t.Fatal("openai unexpectedly matched responses alias")
	}
}

func TestConfigExcludeModels(t *testing.T) {
	config := Config{Prompt: "prompt", Models: []string{"*"}, ExcludeModels: []string{"*-thinking"}}
	if errNormalize := config.Normalize(); errNormalize != nil {
		t.Fatalf("Normalize() error = %v", errNormalize)
	}
	if _, matched := config.Select(Input{Format: "claude", Model: "claude-opus-4-5-thinking"}); matched {
		t.Fatal("excluded model matched")
	}
	if _, matched := config.Select(Input{Format: "claude", Model: "claude-opus-4-5"}); !matched {
		t.Fatal("included model did not match")
	}
}

func TestConfigFirstRuleWins(t *testing.T) {
	config := Config{Rules: []Rule{
		{Prompt: "first", Models: []string{"gpt-*"}},
		{Prompt: "second", Models: []string{"gpt-5"}},
	}}
	if errNormalize := config.Normalize(); errNormalize != nil {
		t.Fatalf("Normalize() error = %v", errNormalize)
	}
	selected, matched := config.Select(Input{Format: "openai", Model: "gpt-5"})
	if !matched || selected.Prompt != "first" {
		t.Fatalf("selection = %+v matched=%v, want first rule", selected, matched)
	}
}

func TestConfigNormalizeDefaults(t *testing.T) {
	config := Config{Prompt: "  prompt  "}
	if errNormalize := config.Normalize(); errNormalize != nil {
		t.Fatalf("Normalize() error = %v", errNormalize)
	}
	if config.Prompt != "prompt" {
		t.Fatalf("prompt = %q, want trimmed", config.Prompt)
	}
	if config.Mode != ModePrepend {
		t.Fatalf("mode = %q, want %q", config.Mode, ModePrepend)
	}
	if !config.DedupeEnabled() {
		t.Fatal("DedupeEnabled() = false, want true")
	}
}

func TestConfigNormalizeRejectsInvalidValues(t *testing.T) {
	if errNormalize := (&Config{Prompt: "p", Mode: "drop"}).Normalize(); errNormalize == nil {
		t.Fatal("invalid mode accepted")
	}
	if errNormalize := (&Config{Rules: []Rule{{Prompt: "p", Mode: "drop"}}}).Normalize(); errNormalize == nil || !strings.Contains(errNormalize.Error(), "rules[0]") {
		t.Fatalf("invalid rule mode error = %v", errNormalize)
	}
	if errNormalize := (&Config{Prompt: "p", Protocols: []string{"ftp"}}).Normalize(); errNormalize == nil {
		t.Fatal("invalid protocol accepted")
	}
}

func TestClientAPIKey(t *testing.T) {
	cases := []struct {
		name    string
		headers http.Header
		want    string
	}{
		{name: "bearer", headers: http.Header{"Authorization": []string{"Bearer abc"}}, want: "abc"},
		{name: "raw authorization", headers: http.Header{"Authorization": []string{"abc"}}, want: "abc"},
		{name: "x-api-key", headers: http.Header{"X-Api-Key": []string{"def"}}, want: "def"},
		{name: "x-goog-api-key", headers: http.Header{"X-Goog-Api-Key": []string{"ghi"}}, want: "ghi"},
		{name: "basic ignored", headers: http.Header{"Authorization": []string{"Basic xyz"}}, want: ""},
		{name: "missing", headers: http.Header{}, want: ""},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			if got := ClientAPIKey(testCase.headers); got != testCase.want {
				t.Fatalf("ClientAPIKey() = %q, want %q", got, testCase.want)
			}
		})
	}
}

func TestWildcardMatch(t *testing.T) {
	cases := []struct {
		pattern string
		value   string
		want    bool
	}{
		{pattern: "*", value: "", want: true},
		{pattern: "*", value: "gpt-4o", want: true},
		{pattern: "gpt-*", value: "gpt-4o", want: true},
		{pattern: "gpt-*", value: "claude", want: false},
		{pattern: "*-thinking", value: "claude-opus-thinking", want: true},
		{pattern: "*haiku*", value: "claude-3-5-haiku-2024", want: true},
		{pattern: "gpt-?o", value: "gpt-4o", want: true},
		{pattern: "GPT-*", value: "gpt-4o", want: true},
		{pattern: "", value: "", want: true},
		{pattern: "", value: "x", want: false},
	}
	for _, testCase := range cases {
		if got := wildcardMatch(testCase.pattern, testCase.value); got != testCase.want {
			t.Fatalf("wildcardMatch(%q, %q) = %v, want %v", testCase.pattern, testCase.value, got, testCase.want)
		}
	}
}
