package webhook

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"reflect"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"
)

type RuleSet struct {
	Version int         `json:"version"`
	Blocks  []RuleBlock `json:"blocks"`
}
type RuleBlock struct {
	ID        string     `json:"id"`
	Name      string     `json:"name"`
	Enabled   *bool      `json:"enabled,omitempty"`
	Target    RuleTarget `json:"target"`
	Action    string     `json:"action"`
	Condition *RuleNode  `json:"condition"`
}
type RuleTarget struct {
	Kind    string `json:"kind"`
	Source  string `json:"source,omitempty"`
	Pointer string `json:"pointer,omitempty"`
}
type RuleOperand struct {
	Kind    string          `json:"kind"`
	Source  string          `json:"source,omitempty"`
	Pointer string          `json:"pointer,omitempty"`
	Value   json.RawMessage `json:"value,omitempty"`
}
type RuleNode struct {
	Kind     string       `json:"kind"`
	Operator string       `json:"operator"`
	Left     *RuleOperand `json:"left,omitempty"`
	Right    *RuleOperand `json:"right,omitempty"`
	Children []*RuleNode  `json:"children,omitempty"`
}
type RuleConditionTrace struct {
	Operator     string                `json:"operator"`
	Matched      bool                  `json:"matched"`
	Left         any                   `json:"left,omitempty"`
	Right        any                   `json:"right,omitempty"`
	LeftMissing  bool                  `json:"left_missing,omitempty"`
	RightMissing bool                  `json:"right_missing,omitempty"`
	Note         string                `json:"note,omitempty"`
	Children     []*RuleConditionTrace `json:"children,omitempty"`
}
type RuleItemTrace struct {
	Index     int                 `json:"index"`
	Matched   bool                `json:"matched"`
	Kept      bool                `json:"kept"`
	Condition *RuleConditionTrace `json:"condition"`
}
type RuleTrace struct {
	ID           string          `json:"id"`
	Name         string          `json:"name"`
	Status       string          `json:"status"`
	Reason       string          `json:"reason,omitempty"`
	InputCount   int             `json:"input_count"`
	OutputCount  int             `json:"output_count"`
	MatchedCount int             `json:"matched_count"`
	RemovedCount int             `json:"removed_count"`
	Input        any             `json:"input,omitempty"`
	Output       any             `json:"output,omitempty"`
	Items        []RuleItemTrace `json:"items,omitempty"`
	Truncated    bool            `json:"truncated,omitempty"`
}
type RuleResult struct {
	Status         string          `json:"status"`
	Body           string          `json:"body"`
	Metadatas      json.RawMessage `json:"metadatas"`
	Trace          []RuleTrace     `json:"trace"`
	TraceTruncated bool            `json:"trace_truncated,omitempty"`
}
type ruleInputError struct {
	Block  string
	Detail string
}

func (e *ruleInputError) Error() string { return "Rule " + e.Block + ": " + e.Detail }
func (e *ruleInputError) Unwrap() error { return ErrPayload }

var ruleIDPattern = regexp.MustCompile(`^[a-zA-Z0-9_-]{1,64}$`)
var rulePointerPattern = regexp.MustCompile(`^(?:/(?:[^~]|~[01])*)*$`)

func decodeRuleSet(raw json.RawMessage, conditions []Condition) (*RuleSet, error) {
	if len(raw) == 0 {
		return nil, nil
	}
	if len(raw) > 64<<10 || len(conditions) > 0 || bytes.Equal(bytes.TrimSpace(raw), []byte("null")) {
		return nil, ErrInvalid
	}
	var rules RuleSet
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	if decoder.Decode(&rules) != nil || decoder.Decode(new(any)) != io.EOF || validateRuleSet(&rules) != nil {
		return nil, ErrInvalid
	}
	return &rules, nil
}
func validRulePointer(p string) bool { return len(p) <= 512 && rulePointerPattern.MatchString(p) }
func legacyRuleSet(conditions []Condition) *RuleSet {
	rules := &RuleSet{Version: 1, Blocks: []RuleBlock{}}
	for index, condition := range conditions {
		pointer := strings.TrimPrefix(condition.Field, "#")
		if !strings.HasPrefix(condition.Field, "#") {
			pointer = "/" + strings.Join(strings.Split(condition.Field, "."), "/")
		}
		field := &RuleOperand{Kind: "field", Source: "body", Pointer: pointer}
		rules.Blocks = append(rules.Blocks, RuleBlock{ID: fmt.Sprintf("legacy-%d", index), Name: condition.Field, Target: RuleTarget{Kind: "request"}, Action: "pass", Condition: &RuleNode{Kind: "group", Operator: "and", Children: []*RuleNode{{Kind: "comparison", Operator: "exists", Left: field}, {Kind: "comparison", Operator: "eq", Left: field, Right: &RuleOperand{Kind: "literal", Value: condition.Equals}}}}})
	}
	return rules
}
func validateRuleSet(rules *RuleSet) error {
	if rules == nil {
		return nil
	}
	if rules.Version != 1 || len(rules.Blocks) > 20 {
		return ErrInvalid
	}
	encoded, err := json.Marshal(rules)
	if err != nil || len(encoded) > 64<<10 {
		return ErrInvalid
	}
	ids := map[string]bool{}
	leaves := 0
	for _, block := range rules.Blocks {
		if !ruleIDPattern.MatchString(block.ID) || ids[block.ID] || utf8.RuneCountInString(block.Name) > 120 || (block.Action != "pass" && block.Action != "block") {
			return ErrInvalid
		}
		ids[block.ID] = true
		array := block.Target.Kind == "array"
		if !array && block.Target.Kind != "request" || array && ((block.Target.Source != "body" && block.Target.Source != "metadatas") || !validRulePointer(block.Target.Pointer)) {
			return ErrInvalid
		}
		if err := validateRuleNode(block.Condition, array, 1, &leaves); err != nil {
			return err
		}
	}
	return nil
}
func validateRuleOperand(o *RuleOperand, item bool) bool {
	if o == nil {
		return false
	}
	if o.Kind == "literal" {
		return len(o.Value) > 0 && len(o.Value) <= 2048 && json.Valid(o.Value)
	}
	return o.Kind == "field" && (o.Source == "body" || o.Source == "metadatas" || item && o.Source == "item") && validRulePointer(o.Pointer)
}
func unaryRuleOperator(op string) bool {
	return op == "exists" || op == "missing" || op == "is_empty" || op == "not_empty"
}
func validateRuleNode(node *RuleNode, item bool, depth int, leaves *int) error {
	if node == nil || depth > 5 {
		return ErrInvalid
	}
	if node.Kind == "group" {
		if depth > 4 || (node.Operator != "and" && node.Operator != "or") || len(node.Children) == 0 || len(node.Children) > 100 || node.Left != nil || node.Right != nil {
			return ErrInvalid
		}
		for _, child := range node.Children {
			if err := validateRuleNode(child, item, depth+1, leaves); err != nil {
				return err
			}
		}
		return nil
	}
	*leaves++
	if *leaves > 100 || node.Kind != "comparison" || len(node.Children) > 0 || !validateRuleOperand(node.Left, item) {
		return ErrInvalid
	}
	switch node.Operator {
	case "eq", "ne", "in", "not_in", "contains", "not_contains", "gt", "gte", "lt", "lte", "overlaps", "not_overlaps", "all_in", "exists", "missing", "is_empty", "not_empty":
	default:
		return ErrInvalid
	}
	if unaryRuleOperator(node.Operator) {
		if node.Right != nil || (node.Operator == "exists" || node.Operator == "missing") && node.Left.Kind != "field" {
			return ErrInvalid
		}
	} else if !validateRuleOperand(node.Right, item) {
		return ErrInvalid
	}
	return nil
}

type ruleEvaluation struct {
	ctx      context.Context
	body     any
	metadata any
	item     any
	budget   int
	sets     map[string]map[string]bool
	literals map[string]any
}

func (e *ruleEvaluation) spend(n int) error {
	e.budget -= n
	if e.budget < 0 {
		return fmt.Errorf("evaluation limit exceeded")
	}
	if err := e.ctx.Err(); err != nil {
		return err
	}
	return nil
}
func (e *ruleEvaluation) operand(o *RuleOperand) (any, bool) {
	if o.Kind == "literal" {
		key := string(o.Value)
		value, ok := e.literals[key]
		if !ok {
			_ = json.Unmarshal(o.Value, &value)
			e.literals[key] = value
		}
		return value, true
	}
	root := e.body
	if o.Source == "metadatas" {
		root = e.metadata
	} else if o.Source == "item" {
		root = e.item
	}
	value, exists := lookup(root, "#"+o.Pointer)
	if !exists {
		return []any{}, false
	}
	return value, true
}
func ruleValueKey(value any) string { encoded, _ := json.Marshal(value); return string(encoded) }
func (e *ruleEvaluation) member(value any, array []any, operand *RuleOperand) (bool, error) {
	key := ""
	if operand.Kind == "literal" {
		key = "literal:" + string(operand.Value)
	} else if operand.Source != "item" {
		key = operand.Source + ":" + operand.Pointer
	}
	if key != "" {
		set, ok := e.sets[key]
		if !ok {
			if err := e.spend(len(array)); err != nil {
				return false, err
			}
			set = map[string]bool{}
			for _, entry := range array {
				set[ruleValueKey(entry)] = true
			}
			e.sets[key] = set
		}
		return set[ruleValueKey(value)], nil
	}
	if err := e.spend(len(array)); err != nil {
		return false, err
	}
	for _, entry := range array {
		if reflect.DeepEqual(value, entry) {
			return true, nil
		}
	}
	return false, nil
}
func ruleEmpty(v any) bool {
	switch v := v.(type) {
	case nil:
		return true
	case string:
		return len(v) == 0
	case []any:
		return len(v) == 0
	case map[string]any:
		return len(v) == 0
	}
	return false
}
func compactRuleValue(value any) any {
	encoded, _ := json.Marshal(value)
	if len(encoded) <= 2048 {
		var copy any
		_ = json.Unmarshal(encoded, &copy)
		return copy
	}
	return map[string]any{"preview": string(encoded[:512]), "truncated": true}
}
func (e *ruleEvaluation) node(node *RuleNode, debug bool) (bool, *RuleConditionTrace, error) {
	if err := e.spend(1); err != nil {
		return false, nil, err
	}
	var trace *RuleConditionTrace
	if debug {
		trace = &RuleConditionTrace{Operator: node.Operator}
	}
	if node.Kind == "group" {
		matched := node.Operator == "and"
		stopped := false
		for _, child := range node.Children {
			if stopped {
				if debug {
					trace.Children = append(trace.Children, &RuleConditionTrace{Operator: child.Operator, Note: "short_circuit: not evaluated"})
				}
				continue
			}
			result, childTrace, err := e.node(child, debug)
			if debug {
				trace.Children = append(trace.Children, childTrace)
			}
			if err != nil {
				return false, trace, err
			}
			matched = result
			stopped = (node.Operator == "and" && !result) || (node.Operator == "or" && result)
		}
		if debug {
			trace.Matched = matched
		}
		return matched, trace, nil
	}
	left, leftExists := e.operand(node.Left)
	var right any
	rightExists := true
	if node.Right != nil {
		right, rightExists = e.operand(node.Right)
	}
	if debug {
		trace.Left = compactRuleValue(left)
		trace.LeftMissing = !leftExists
		if node.Right != nil {
			trace.Right = compactRuleValue(right)
			trace.RightMissing = !rightExists
		}
	}
	matched := false
	var err error
	switch node.Operator {
	case "eq":
		matched = reflect.DeepEqual(left, right)
	case "ne":
		matched = !reflect.DeepEqual(left, right)
	case "exists":
		matched = leftExists
	case "missing":
		matched = !leftExists
	case "is_empty":
		matched = ruleEmpty(left)
	case "not_empty":
		matched = !ruleEmpty(left)
	case "gt", "gte", "lt", "lte":
		a, okA := left.(float64)
		b, okB := right.(float64)
		if !okA || !okB {
			err = fmt.Errorf("numeric comparison requires two numbers")
		} else {
			switch node.Operator {
			case "gt":
				matched = a > b
			case "gte":
				matched = a >= b
			case "lt":
				matched = a < b
			case "lte":
				matched = a <= b
			}
		}
	case "in", "not_in":
		values, ok := right.([]any)
		if !ok {
			err = fmt.Errorf("in requires an array on the right")
		} else {
			matched, err = e.member(left, values, node.Right)
			if node.Operator == "not_in" {
				matched = !matched
			}
		}
	case "contains", "not_contains":
		switch values := left.(type) {
		case string:
			text, ok := right.(string)
			if !ok {
				err = fmt.Errorf("text contains requires text on both sides")
			} else {
				matched = strings.Contains(values, text)
			}
		case []any:
			matched, err = e.member(right, values, node.Left)
		default:
			err = fmt.Errorf("contains requires text or an array on the left")
		}
		if node.Operator == "not_contains" {
			matched = !matched
		}
	case "overlaps", "not_overlaps", "all_in":
		a, okA := left.([]any)
		b, okB := right.([]any)
		if !okA || !okB {
			err = fmt.Errorf("array comparison requires arrays on both sides")
			break
		}
		matched = node.Operator == "all_in"
		for _, entry := range a {
			var found bool
			found, err = e.member(entry, b, node.Right)
			if err != nil {
				break
			}
			if node.Operator == "all_in" {
				if !found {
					matched = false
					break
				}
			} else if found {
				matched = true
				break
			}
		}
		if node.Operator == "not_overlaps" {
			matched = !matched
		}
	}
	if debug {
		trace.Matched = matched
		if err != nil {
			trace.Note = err.Error()
		}
	}
	return matched, trace, err
}
func replaceRuleArray(root any, pointer string, value []any) (any, error) {
	if pointer == "" {
		return value, nil
	}
	slash := strings.LastIndex(pointer, "/")
	parent, exists := lookup(root, "#"+pointer[:slash])
	if !exists {
		return root, fmt.Errorf("array parent is missing")
	}
	key := strings.ReplaceAll(strings.ReplaceAll(pointer[slash+1:], "~1", "/"), "~0", "~")
	switch parent := parent.(type) {
	case map[string]any:
		parent[key] = value
	case []any:
		index, err := strconv.Atoi(key)
		if err != nil || index < 0 || index >= len(parent) {
			return root, fmt.Errorf("array index is invalid")
		}
		parent[index] = value
	default:
		return root, fmt.Errorf("array parent is invalid")
	}
	return root, nil
}

// A direct membership rule on an array filters that field, rather than testing
// whether the entire array is itself an entry in the right-hand list.
func scopedMembership(block RuleBlock, e *ruleEvaluation) (RuleBlock, bool) {
	if block.Target.Kind != "request" {
		return block, false
	}
	node := block.Condition
	var groups []*RuleNode
	for node.Kind == "group" && len(node.Children) == 1 {
		groups = append(groups, node)
		node = node.Children[0]
	}
	if node.Kind != "comparison" || (node.Operator != "in" && node.Operator != "not_in") || node.Left.Kind != "field" {
		return block, false
	}
	value, exists := e.operand(node.Left)
	if _, array := value.([]any); !exists || !array {
		return block, false
	}
	block.Target = RuleTarget{Kind: "array", Source: node.Left.Source, Pointer: node.Left.Pointer}
	condition := *node
	condition.Left = &RuleOperand{Kind: "field", Source: "item"}
	block.Condition = &condition
	for index := len(groups) - 1; index >= 0; index-- {
		group := *groups[index]
		group.Children = []*RuleNode{block.Condition}
		block.Condition = &group
	}
	return block, true
}

func evaluateRuleSet(ctx context.Context, rules *RuleSet, body []byte, metadata json.RawMessage, debug bool) (result RuleResult, err error) {
	result = RuleResult{Status: "pass", Body: string(body), Metadatas: metadata, Trace: []RuleTrace{}}
	if len(result.Metadatas) == 0 {
		result.Metadatas = json.RawMessage(`{}`)
	}
	if rules == nil {
		return result, nil
	}
	if err = validateRuleSet(rules); err != nil {
		return result, err
	}
	enabled := false
	for _, b := range rules.Blocks {
		enabled = enabled || b.Enabled == nil || *b.Enabled
	}
	e := &ruleEvaluation{ctx: ctx, budget: 1000000, literals: map[string]any{}}
	if enabled && (json.Unmarshal(body, &e.body) != nil || json.Unmarshal(result.Metadatas, &e.metadata) != nil) {
		result.Status = "error"
		return result, &ruleInputError{Detail: "body and metadata must be valid JSON"}
	}
	bodyChanged, metadataChanged := false, false
	traceBudget := 1 << 20
	defer func() {
		if bodyChanged {
			raw, _ := json.Marshal(e.body)
			result.Body = string(raw)
		}
		if metadataChanged {
			result.Metadatas, _ = json.Marshal(e.metadata)
		}
	}()
	for blockIndex, block := range rules.Blocks {
		trace := RuleTrace{ID: block.ID, Name: block.Name, Status: "continue"}
		e.sets = map[string]map[string]bool{}
		if block.Enabled != nil && !*block.Enabled {
			trace.Status = "disabled"
			if debug {
				result.Trace = append(result.Trace, trace)
			}
			continue
		}
		block, scoped := scopedMembership(block, e)
		var input any = e.body
		if block.Target.Kind == "array" {
			root := e.body
			if block.Target.Source == "metadatas" {
				root = e.metadata
			}
			var exists bool
			input, exists = lookup(root, "#"+block.Target.Pointer)
			if !exists {
				input = []any{}
			}
		}
		if debug {
			trace.Input = compactRuleValue(input)
		}
		run := func(value any, index int) (bool, error) {
			e.item = value
			matched, condition, evalErr := e.node(block.Condition, debug && len(trace.Items) < 25)
			kept := matched
			if block.Action == "block" {
				kept = !matched
			}
			if matched {
				trace.MatchedCount++
			}
			if debug && len(trace.Items) < 25 {
				trace.Items = append(trace.Items, RuleItemTrace{Index: index, Matched: matched, Kept: kept, Condition: condition})
			}
			return kept, evalErr
		}
		if block.Target.Kind == "request" {
			trace.InputCount = 1
			var kept bool
			kept, err = run(nil, -1)
			if kept {
				trace.OutputCount = 1
			} else {
				result.Status = "skipped"
				trace.Status = "skipped"
				trace.Reason = "request did not pass this block"
			}
			trace.Output = e.body
		} else {
			values, ok := input.([]any)
			if !ok {
				err = fmt.Errorf("filter target must be an array")
			} else {
				trace.InputCount = len(values)
				kept := make([]any, 0, len(values))
				for index, value := range values {
					var keep bool
					keep, err = run(value, index)
					if err != nil {
						break
					}
					if keep {
						kept = append(kept, value)
					}
				}
				trace.OutputCount = len(kept)
				trace.Output = kept
				if err == nil && len(kept) != len(values) {
					if block.Target.Source == "body" {
						e.body, err = replaceRuleArray(e.body, block.Target.Pointer, kept)
						bodyChanged = true
					} else {
						e.metadata, err = replaceRuleArray(e.metadata, block.Target.Pointer, kept)
						metadataChanged = true
					}
				}
				if err == nil && len(kept) == 0 && !scoped {
					result.Status = "skipped"
					trace.Status = "skipped"
					trace.Reason = "target array has no remaining items"
				}
			}
		}
		trace.RemovedCount = trace.InputCount - trace.OutputCount
		if err != nil {
			result.Status = "error"
			trace.Status = "error"
			trace.Reason = err.Error()
			err = &ruleInputError{Block: block.Name, Detail: err.Error()}
		}
		if debug {
			trace.Output = compactRuleValue(trace.Output)
			if trace.InputCount > len(trace.Items) && block.Target.Kind == "array" {
				trace.Truncated = true
			}
			encoded, _ := json.Marshal(trace)
			if len(encoded) > traceBudget-20000 {
				trace.Input = nil
				trace.Output = nil
				trace.Items = nil
				trace.Truncated = true
				encoded, _ = json.Marshal(trace)
			}
			traceBudget -= len(encoded)
			result.TraceTruncated = result.TraceTruncated || trace.Truncated
			result.Trace = append(result.Trace, trace)
		}
		if err != nil || result.Status == "skipped" {
			if debug {
				for _, next := range rules.Blocks[blockIndex+1:] {
					result.Trace = append(result.Trace, RuleTrace{ID: next.ID, Name: next.Name, Status: "not_evaluated", Reason: "stopped by a previous block"})
				}
			}
			return result, err
		}
	}
	return result, nil
}
