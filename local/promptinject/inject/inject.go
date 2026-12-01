package inject

import (
	"strings"

	json "github.com/MoeForge/moego/json"
)

// Options carries per-request injection settings.
type Options struct {
	Format string
	Marker string
	Dedupe bool
}

type chatMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type textContentPart struct {
	Type string `json:"type"`
	Text string `json:"text"`
}

type claudeTextBlock struct {
	Type string `json:"type"`
	Text string `json:"text"`
}

type geminiTextPart struct {
	Text string `json:"text"`
}

// Apply injects rule.Prompt into the source-format request body.
// It returns the original body and false when nothing was changed.
func Apply(body []byte, rule Rule, opts Options) ([]byte, bool) {
	prompt := strings.TrimSpace(rule.Prompt)
	if len(body) == 0 || prompt == "" {
		return body, false
	}
	mode := normalizeMode(rule.Mode)
	switch canonicalProtocol(opts.Format) {
	case ProtocolOpenAI:
		return applyOpenAIChat(body, prompt, mode, opts.Marker, opts.Dedupe)
	case ProtocolResponses:
		return applyResponses(body, prompt, mode, opts.Marker, opts.Dedupe)
	case ProtocolClaude:
		return applyClaude(body, prompt, mode, opts.Marker, opts.Dedupe)
	case ProtocolGemini:
		return applyGemini(body, prompt, mode, opts.Marker, opts.Dedupe)
	default:
		return body, false
	}
}

func applyOpenAIChat(body []byte, prompt, mode, marker string, dedupe bool) ([]byte, bool) {
	root, ok := unmarshalRoot(body)
	if !ok {
		return body, false
	}
	rawMessages, exists := root["messages"]
	if !exists {
		return body, false
	}
	messages, ok := unmarshalArray(rawMessages)
	if !ok {
		return body, false
	}

	systemIndex := -1
	systemText := ""
	for index, item := range messages {
		message, okMessage := unmarshalObject(item)
		if !okMessage {
			continue
		}
		role, _ := unmarshalString(message["role"])
		if role != "system" && role != "developer" {
			continue
		}
		if systemIndex < 0 {
			systemIndex = index
			systemText = chatContentText(message["content"])
		}
	}
	if dedupeSkip(systemText, prompt, marker, dedupe, mode) {
		return body, false
	}

	insertSystem := func() bool {
		raw, errMarshal := json.Marshal(chatMessage{Role: "system", Content: prompt})
		if errMarshal != nil {
			return false
		}
		messages = append([]json.RawMessage{json.RawMessage(raw)}, messages...)
		return true
	}

	switch mode {
	case ModeAppend:
		if systemIndex >= 0 {
			updated, okUpdate := appendChatContent(messages[systemIndex], prompt)
			if !okUpdate {
				return body, false
			}
			messages[systemIndex] = updated
		} else if !insertSystem() {
			return body, false
		}
	case ModeReplace:
		if systemIndex >= 0 {
			updated, okUpdate := replaceChatContent(messages[systemIndex], prompt)
			if !okUpdate {
				return body, false
			}
			messages[systemIndex] = updated
		} else if !insertSystem() {
			return body, false
		}
	default:
		if !insertSystem() {
			return body, false
		}
	}

	newMessages, ok := marshalArray(messages)
	if !ok {
		return body, false
	}
	root["messages"] = newMessages
	return marshalRoot(root)
}

func applyResponses(body []byte, prompt, mode, marker string, dedupe bool) ([]byte, bool) {
	root, ok := unmarshalRoot(body)
	if !ok {
		return body, false
	}
	raw, exists := root["instructions"]
	existing := ""
	hasString := false
	hasNonString := false
	if exists && len(raw) > 0 && string(raw) != "null" {
		if value, okString := unmarshalString(raw); okString {
			existing = value
			hasString = true
		} else {
			hasNonString = true
		}
	}
	if hasString && dedupeSkip(existing, prompt, marker, dedupe, mode) {
		return body, false
	}
	if hasNonString && mode != ModeReplace {
		return body, false
	}

	next := prompt
	if mode != ModeReplace && hasString {
		next = joinSystem(existing, prompt, mode == ModePrepend)
	}
	if mode != ModeReplace && !hasString && !hasNonString {
		next = prompt
	}
	marshaled, ok := marshalString(next)
	if !ok {
		return body, false
	}
	root["instructions"] = marshaled
	return marshalRoot(root)
}

func applyClaude(body []byte, prompt, mode, marker string, dedupe bool) ([]byte, bool) {
	root, ok := unmarshalRoot(body)
	if !ok {
		return body, false
	}
	raw, exists := root["system"]
	kind := 0
	existing := ""
	var blocks []json.RawMessage
	if exists && len(raw) > 0 && string(raw) != "null" {
		if value, okString := unmarshalString(raw); okString {
			kind = 1
			existing = value
		} else if values, okArray := unmarshalArray(raw); okArray {
			kind = 2
			blocks = values
			existing = claudeBlocksText(blocks)
		} else {
			return body, false
		}
	}
	if dedupeSkip(existing, prompt, marker, dedupe, mode) {
		return body, false
	}

	switch mode {
	case ModeReplace:
		root["system"], _ = marshalString(prompt)
	case ModeAppend:
		switch kind {
		case 1:
			root["system"], _ = marshalString(joinSystem(existing, prompt, false))
		case 2:
			block, okBlock := newClaudeBlock(prompt)
			if !okBlock {
				return body, false
			}
			blocks = append(blocks, block)
			marshaled, okArray := marshalArray(blocks)
			if !okArray {
				return body, false
			}
			root["system"] = marshaled
		default:
			root["system"], _ = marshalString(prompt)
		}
	default:
		switch kind {
		case 1:
			root["system"], _ = marshalString(joinSystem(existing, prompt, true))
		case 2:
			block, okBlock := newClaudeBlock(prompt)
			if !okBlock {
				return body, false
			}
			blocks = append([]json.RawMessage{block}, blocks...)
			marshaled, okArray := marshalArray(blocks)
			if !okArray {
				return body, false
			}
			root["system"] = marshaled
		default:
			root["system"], _ = marshalString(prompt)
		}
	}
	return marshalRoot(root)
}

func applyGemini(body []byte, prompt, mode, marker string, dedupe bool) ([]byte, bool) {
	root, ok := unmarshalRoot(body)
	if !ok {
		return body, false
	}
	key := ""
	var raw json.RawMessage
	if value, exists := root["systemInstruction"]; exists {
		key = "systemInstruction"
		raw = value
	} else if value, exists := root["system_instruction"]; exists {
		key = "system_instruction"
		raw = value
	}

	existing := ""
	var system map[string]json.RawMessage
	var parts []json.RawMessage
	if key != "" && len(raw) > 0 && string(raw) != "null" {
		if value, okString := unmarshalString(raw); okString {
			existing = value
		} else if value, okObject := unmarshalObject(raw); okObject {
			system = value
			if values, okParts := unmarshalArray(value["parts"]); okParts {
				parts = values
			}
			existing = geminiPartsText(parts)
		} else {
			return body, false
		}
	}
	if dedupeSkip(existing, prompt, marker, dedupe, mode) {
		return body, false
	}

	if key == "" {
		key = "systemInstruction"
	}
	if mode == ModeReplace {
		system = nil
		parts = nil
	}
	if mode != ModeReplace && existing != "" && system == nil {
		existingPart, okPart := newGeminiPart(existing)
		if !okPart {
			return body, false
		}
		parts = append(parts, existingPart)
	}
	newPart, okPart := newGeminiPart(prompt)
	if !okPart {
		return body, false
	}
	if mode == ModeAppend {
		parts = append(parts, newPart)
	} else {
		parts = append([]json.RawMessage{newPart}, parts...)
	}
	if system == nil {
		system = make(map[string]json.RawMessage)
	}
	marshaledParts, okParts := marshalArray(parts)
	if !okParts {
		return body, false
	}
	system["parts"] = marshaledParts
	marshaledSystem, okSystem := marshalObject(system)
	if !okSystem {
		return body, false
	}
	root[key] = marshaledSystem
	return marshalRoot(root)
}

func appendChatContent(raw json.RawMessage, prompt string) (json.RawMessage, bool) {
	message, ok := unmarshalObject(raw)
	if !ok {
		return nil, false
	}
	content, exists := message["content"]
	if !exists || len(content) == 0 || string(content) == "null" {
		message["content"], _ = marshalString(prompt)
		return marshalObject(message)
	}
	if text, okString := unmarshalString(content); okString {
		message["content"], _ = marshalString(joinSystem(text, prompt, false))
		return marshalObject(message)
	}
	parts, okArray := unmarshalArray(content)
	if !okArray {
		return nil, false
	}
	part, errMarshal := json.Marshal(textContentPart{Type: "text", Text: prompt})
	if errMarshal != nil {
		return nil, false
	}
	parts = append(parts, json.RawMessage(part))
	marshaled, okParts := marshalArray(parts)
	if !okParts {
		return nil, false
	}
	message["content"] = marshaled
	return marshalObject(message)
}

func replaceChatContent(raw json.RawMessage, prompt string) (json.RawMessage, bool) {
	message, ok := unmarshalObject(raw)
	if !ok {
		return nil, false
	}
	message["content"], _ = marshalString(prompt)
	return marshalObject(message)
}

func chatContentText(raw json.RawMessage) string {
	if len(raw) == 0 {
		return ""
	}
	if value, ok := unmarshalString(raw); ok {
		return value
	}
	parts, ok := unmarshalArray(raw)
	if !ok {
		return ""
	}
	texts := make([]string, 0, len(parts))
	for _, part := range parts {
		object, okObject := unmarshalObject(part)
		if !okObject {
			continue
		}
		if text, okText := unmarshalString(object["text"]); okText {
			texts = append(texts, text)
		}
	}
	return strings.Join(texts, "\n")
}

func claudeBlocksText(blocks []json.RawMessage) string {
	texts := make([]string, 0, len(blocks))
	for _, block := range blocks {
		object, ok := unmarshalObject(block)
		if !ok {
			continue
		}
		if text, okText := unmarshalString(object["text"]); okText {
			texts = append(texts, text)
		}
	}
	return strings.Join(texts, "\n")
}

func geminiPartsText(parts []json.RawMessage) string {
	texts := make([]string, 0, len(parts))
	for _, part := range parts {
		object, ok := unmarshalObject(part)
		if !ok {
			continue
		}
		if text, okText := unmarshalString(object["text"]); okText {
			texts = append(texts, text)
		}
	}
	return strings.Join(texts, "\n")
}

func newClaudeBlock(prompt string) (json.RawMessage, bool) {
	raw, errMarshal := json.Marshal(claudeTextBlock{Type: "text", Text: prompt})
	if errMarshal != nil {
		return nil, false
	}
	return json.RawMessage(raw), true
}

func newGeminiPart(prompt string) (json.RawMessage, bool) {
	raw, errMarshal := json.Marshal(geminiTextPart{Text: prompt})
	if errMarshal != nil {
		return nil, false
	}
	return json.RawMessage(raw), true
}

func dedupeSkip(existing, prompt, marker string, dedupe bool, mode string) bool {
	if marker != "" {
		return strings.Contains(existing, marker)
	}
	if !dedupe {
		return false
	}
	trimmedPrompt := strings.TrimSpace(prompt)
	if trimmedPrompt == "" {
		return true
	}
	if mode == ModeReplace {
		return strings.TrimSpace(existing) == trimmedPrompt
	}
	return strings.Contains(existing, trimmedPrompt)
}

func joinSystem(existing, prompt string, prepend bool) string {
	existing = strings.TrimSpace(existing)
	if existing == "" {
		return prompt
	}
	if prepend {
		return prompt + "\n\n" + existing
	}
	return existing + "\n\n" + prompt
}

func unmarshalRoot(body []byte) (map[string]json.RawMessage, bool) {
	var root map[string]json.RawMessage
	if errUnmarshal := json.Unmarshal(body, &root); errUnmarshal != nil || root == nil {
		return nil, false
	}
	return root, true
}

func marshalRoot(root map[string]json.RawMessage) ([]byte, bool) {
	raw, errMarshal := json.Marshal(root)
	if errMarshal != nil {
		return nil, false
	}
	return raw, true
}

func unmarshalObject(raw json.RawMessage) (map[string]json.RawMessage, bool) {
	if len(raw) == 0 {
		return nil, false
	}
	var object map[string]json.RawMessage
	if errUnmarshal := json.Unmarshal(raw, &object); errUnmarshal != nil || object == nil {
		return nil, false
	}
	return object, true
}

func marshalObject(object map[string]json.RawMessage) (json.RawMessage, bool) {
	raw, errMarshal := json.Marshal(object)
	if errMarshal != nil {
		return nil, false
	}
	return json.RawMessage(raw), true
}

func unmarshalArray(raw json.RawMessage) ([]json.RawMessage, bool) {
	if len(raw) == 0 {
		return nil, false
	}
	var items []json.RawMessage
	if errUnmarshal := json.Unmarshal(raw, &items); errUnmarshal != nil {
		return nil, false
	}
	return items, true
}

func marshalArray(items []json.RawMessage) (json.RawMessage, bool) {
	raw, errMarshal := json.Marshal(items)
	if errMarshal != nil {
		return nil, false
	}
	return json.RawMessage(raw), true
}

func unmarshalString(raw json.RawMessage) (string, bool) {
	if len(raw) == 0 {
		return "", false
	}
	var value string
	if errUnmarshal := json.Unmarshal(raw, &value); errUnmarshal != nil {
		return "", false
	}
	return value, true
}

func marshalString(value string) (json.RawMessage, bool) {
	raw, errMarshal := json.Marshal(value)
	if errMarshal != nil {
		return nil, false
	}
	return json.RawMessage(raw), true
}
