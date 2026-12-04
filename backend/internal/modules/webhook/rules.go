package webhook

import (
	"context"
	"encoding/json"
	"reflect"
	"regexp"
	"strconv"
	"strings"
)

var fieldPattern = regexp.MustCompile(`^[a-zA-Z0-9_-]+(?:\.[a-zA-Z0-9_-]+)*$`)
var placeholderPattern = regexp.MustCompile(`\{\{(?:body|metadatas)(?:\.([a-zA-Z0-9_-]+(?:\.[a-zA-Z0-9_-]+)*)|(#(?:/[^{}]*)?))?\}\}`)
var pointerPattern = regexp.MustCompile(`^#(?:/(?:[^~{}]|~[01])*)*$`)

func normalizeRules(mode string, template json.RawMessage, conditions []Condition) (string, json.RawMessage, []Condition, error) {
	if mode == "" {
		mode = "original"
	}
	if mode != "original" && mode != "template" || len(conditions) > 20 {
		return "", nil, nil, ErrInvalid
	}
	if conditions == nil {
		conditions = []Condition{}
	}
	for _, condition := range conditions {
		if len(condition.Field) > 128 || !(fieldPattern.MatchString(condition.Field) || pointerPattern.MatchString(condition.Field)) || len(condition.Equals) > 2048 || !json.Valid(condition.Equals) {
			return "", nil, nil, ErrInvalid
		}
	}
	if mode == "original" {
		return mode, nil, conditions, nil
	}
	var value any
	if len(template) == 0 || len(template) > 8192 || json.Unmarshal(template, &value) != nil || !validTemplate(value) {
		return "", nil, nil, ErrInvalid
	}
	return mode, template, conditions, nil
}

func validTemplate(value any) bool {
	switch value := value.(type) {
	case string:
		remaining := placeholderPattern.ReplaceAllString(value, "")
		return !strings.Contains(remaining, "{{") && !strings.Contains(remaining, "}}")
	case map[string]any:
		for key, child := range value {
			if strings.Contains(key, "{{") || !validTemplate(child) {
				return false
			}
		}
	case []any:
		for _, child := range value {
			if !validTemplate(child) {
				return false
			}
		}
	}
	return true
}

func lookup(body any, field string) (any, bool) {
	if field == "" {
		return body, true
	}
	value := body
	keys := strings.Split(field, ".")
	if field == "#" {
		return body, true
	}
	if strings.HasPrefix(field, "#/") {
		keys = strings.Split(field[2:], "/")
		for index, key := range keys {
			keys[index] = strings.ReplaceAll(strings.ReplaceAll(key, "~1", "/"), "~0", "~")
		}
	}
	for _, key := range keys {
		switch container := value.(type) {
		case map[string]any:
			var exists bool
			value, exists = container[key]
			if !exists {
				return nil, false
			}
		case []any:
			index, err := strconv.Atoi(key)
			if err != nil || index < 0 || index >= len(container) {
				return nil, false
			}
			value = container[index]
		default:
			return nil, false
		}
	}
	return value, true
}

func preparePayload(endpoint Endpoint, body []byte, contentType string, metadata ...json.RawMessage) ([]byte, string, error) {
	return preparePayloadWithContext(context.Background(), endpoint, body, contentType, metadata...)
}
func preparePayloadWithContext(ctx context.Context, endpoint Endpoint, body []byte, contentType string, metadata ...json.RawMessage) ([]byte, string, error) {
	if endpoint.Rules != nil {
		var meta json.RawMessage
		if len(metadata) > 0 {
			meta = metadata[0]
		}
		result, err := evaluateRuleSet(ctx, endpoint.Rules, body, meta, false)
		if err != nil {
			return nil, "", err
		}
		if result.Status == "skipped" {
			return nil, "", ErrSkipped
		}
		if string(body) != result.Body {
			contentType = "application/json"
		}
		body = []byte(result.Body)
		metadata = []json.RawMessage{result.Metadatas}
		endpoint.Conditions = nil
	}
	if len(endpoint.Conditions) == 0 && endpoint.BodyMode != "template" {
		return body, contentType, nil
	}
	var payload any
	if json.Unmarshal(body, &payload) != nil && (len(endpoint.Conditions) > 0 || strings.Contains(string(endpoint.BodyTemplate), "{{body")) {
		return nil, "", ErrPayload
	}
	for _, condition := range endpoint.Conditions {
		actual, exists := lookup(payload, condition.Field)
		var expected any
		if json.Unmarshal(condition.Equals, &expected) != nil {
			return nil, "", ErrPayload
		}
		if !exists || !reflect.DeepEqual(actual, expected) {
			return nil, "", ErrSkipped
		}
	}
	if endpoint.BodyMode != "template" {
		return body, contentType, nil
	}
	var template any
	if json.Unmarshal(endpoint.BodyTemplate, &template) != nil {
		return nil, "", ErrPayload
	}
	budget := maxBodyBytes
	output, err := renderTemplate(template, payload, &budget, metadata...)
	if err != nil {
		return nil, "", err
	}
	encoded, err := json.Marshal(output)
	if err != nil || len(encoded) > maxBodyBytes {
		return nil, "", ErrPayload
	}
	return encoded, "application/json", nil
}

func renderTemplate(template, payload any, budget *int, metadata ...json.RawMessage) (any, error) {
	switch template := template.(type) {
	case map[string]any:
		result := map[string]any{}
		for key, child := range template {
			value, err := renderTemplate(child, payload, budget, metadata...)
			if err != nil {
				return nil, err
			}
			result[key] = value
		}
		return result, nil
	case []any:
		result := make([]any, len(template))
		for index, child := range template {
			value, err := renderTemplate(child, payload, budget, metadata...)
			if err != nil {
				return nil, err
			}
			result[index] = value
		}
		return result, nil
	case string:
		matches := placeholderPattern.FindAllStringSubmatchIndex(template, -1)
		if len(matches) == 0 {
			return template, nil
		}
		source := func(match []int) any {
			if strings.HasPrefix(template[match[0]:match[1]], "{{metadatas") {
				value := any(map[string]any{})
				if len(metadata) > 0 && len(metadata[0]) > 0 {
					_ = json.Unmarshal(metadata[0], &value)
				}
				return value
			}
			return payload
		}
		field := func(match []int) string {
			if match[2] < 0 {
				if match[4] >= 0 {
					return template[match[4]:match[5]]
				}
				return ""
			}
			return template[match[2]:match[3]]
		}
		if len(matches) == 1 && matches[0][0] == 0 && matches[0][1] == len(template) {
			value, exists := lookup(source(matches[0]), field(matches[0]))
			if !exists && !strings.HasPrefix(template[matches[0][0]:matches[0][1]], "{{metadatas") {
				return nil, ErrPayload
			}
			encoded, err := json.Marshal(value)
			if err != nil || len(encoded) > *budget {
				return nil, ErrPayload
			}
			*budget -= len(encoded)
			return value, nil
		}
		var builder strings.Builder
		position := 0
		for _, match := range matches {
			value, exists := lookup(source(match), field(match))
			if !exists && !strings.HasPrefix(template[match[0]:match[1]], "{{metadatas") {
				return nil, ErrPayload
			}
			var text string
			switch value := value.(type) {
			case string:
				text = value
			case nil:
				if !exists {
					text = ""
				} else {
					text = "null"
				}
			case bool, float64:
				encoded, _ := json.Marshal(value)
				text = string(encoded)
			default:
				return nil, ErrPayload
			}
			if len(text) > *budget {
				return nil, ErrPayload
			}
			*budget -= len(text)
			builder.WriteString(template[position:match[0]])
			builder.WriteString(text)
			position = match[1]
		}
		builder.WriteString(template[position:])
		return builder.String(), nil
	default:
		return template, nil
	}
}
