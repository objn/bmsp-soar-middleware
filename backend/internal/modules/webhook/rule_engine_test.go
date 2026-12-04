package webhook

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"testing"
)

func rf(source, pointer string) *RuleOperand {
	return &RuleOperand{Kind: "field", Source: source, Pointer: pointer}
}
func rl(value string) *RuleOperand {
	return &RuleOperand{Kind: "literal", Value: json.RawMessage(value)}
}
func rc(op string, left, right *RuleOperand) *RuleNode {
	return &RuleNode{Kind: "comparison", Operator: op, Left: left, Right: right}
}
func rb(id, action string, target RuleTarget, condition *RuleNode) RuleBlock {
	return RuleBlock{ID: id, Name: id, Action: action, Target: target, Condition: condition}
}
func rjson(t *testing.T, raw string) any {
	t.Helper()
	var v any
	if err := json.Unmarshal([]byte(raw), &v); err != nil {
		t.Fatal(err)
	}
	return v
}

func TestRuleMembershipPassAndBlock(t *testing.T) {
	for _, tc := range []struct{ op, action, status string }{{"in", "pass", "pass"}, {"not_in", "pass", "skipped"}, {"in", "block", "skipped"}, {"not_in", "block", "pass"}} {
		t.Run(tc.op+tc.action, func(t *testing.T) {
			rules := &RuleSet{Version: 1, Blocks: []RuleBlock{rb("ip", tc.action, RuleTarget{Kind: "request"}, rc(tc.op, rf("body", "/ip"), rf("metadatas", "/blockip")))}}
			result, err := evaluateRuleSet(context.Background(), rules, []byte(`{"ip":"1.2.3.4"}`), json.RawMessage(`{"blockip":["1.2.3.4"]}`), true)
			if err != nil || result.Status != tc.status {
				t.Fatalf("%+v, %v", result, err)
			}
		})
	}
}

func TestRuleArrayMembershipScopesOnlyLeftField(t *testing.T) {
	for _, tc := range []struct{ op, action, want string }{
		{"in", "pass", `["a","a"]`},
		{"in", "block", `["b"]`},
		{"not_in", "pass", `["b"]`},
		{"not_in", "block", `["a","a"]`},
	} {
		t.Run(tc.op+tc.action, func(t *testing.T) {
			condition := &RuleNode{Kind: "group", Operator: "and", Children: []*RuleNode{rc(tc.op, rf("body", "/ip"), rf("metadatas", "/blockip"))}}
			rules := &RuleSet{Version: 1, Blocks: []RuleBlock{rb("ip", tc.action, RuleTarget{Kind: "request"}, condition)}}
			body := []byte(`{"ip":["a","b","a"],"customer":"CAAT","nested":{"untouched":[1,2]}}`)
			metadata := json.RawMessage(`{"blockip":["a"]}`)
			result, err := evaluateRuleSet(context.Background(), rules, body, metadata, true)
			want := `{"ip":` + tc.want + `,"customer":"CAAT","nested":{"untouched":[1,2]}}`
			if err != nil || result.Status != "pass" || !reflect.DeepEqual(rjson(t, result.Body), rjson(t, want)) {
				t.Fatal(result, err)
			}
			if result.Trace[0].InputCount != 3 || condition.Children[0].Left.Source != "body" || string(result.Metadatas) != string(metadata) {
				t.Fatal("incorrect trace or mutated configuration/metadata", result)
			}
			trace := result.Trace[0].Items[0].Condition
			if trace.Operator != "and" || len(trace.Children) != 1 || trace.Children[0].Left != "a" {
				t.Fatal("trace must retain the editor condition structure", trace)
			}
			runtime, _, err := preparePayload(Endpoint{BodyMode: "original", Rules: rules}, body, "application/json", metadata)
			if err != nil || string(runtime) != result.Body {
				t.Fatal(string(runtime), err)
			}
		})
	}
}

func TestRuleScopedMembershipEmptyAndMetadata(t *testing.T) {
	rules := &RuleSet{Version: 1, Blocks: []RuleBlock{
		rb("ip", "pass", RuleTarget{Kind: "request"}, rc("in", rf("body", "/ip"), rf("metadatas", "/blockip"))),
		rb("metadata", "pass", RuleTarget{Kind: "request"}, rc("in", rf("metadatas", "/items"), rl(`["keep"]`))),
	}}
	for _, ip := range []string{`[]`, `["absent"]`} {
		result, err := evaluateRuleSet(context.Background(), rules, []byte(`{"ip":`+ip+`,"customer":"CAAT"}`), json.RawMessage(`{"blockip":["a"],"items":["keep","remove"]}`), true)
		if err != nil || result.Status != "pass" || !reflect.DeepEqual(rjson(t, result.Body), rjson(t, `{"ip":[],"customer":"CAAT"}`)) || result.Trace[1].Status != "continue" {
			t.Fatal(result, err)
		}
		if !reflect.DeepEqual(rjson(t, string(result.Metadatas)), rjson(t, `{"blockip":["a"],"items":["keep"]}`)) {
			t.Fatal(result)
		}
	}
}

func TestRulePipelineDoesNotResurrectItems(t *testing.T) {
	target := RuleTarget{Kind: "array", Source: "body", Pointer: "/items"}
	rules := &RuleSet{Version: 1, Blocks: []RuleBlock{
		rb("remove-b", "block", target, rc("eq", rf("item", ""), rl(`"b"`))),
		rb("keep-c", "pass", target, rc("eq", rf("item", ""), rl(`"c"`))),
	}}
	result, err := evaluateRuleSet(context.Background(), rules, []byte(`{"items":["a","b","c"]}`), nil, true)
	if err != nil || result.Status != "pass" {
		t.Fatal(result, err)
	}
	if !reflect.DeepEqual(rjson(t, result.Body), rjson(t, `{"items":["c"]}`)) {
		t.Fatal(result.Body)
	}
	if result.Trace[0].OutputCount != 2 || result.Trace[1].InputCount != 2 || result.Trace[1].OutputCount != 1 {
		t.Fatal(result.Trace)
	}
	// Runtime uses exactly the same filtered payload as debug.
	runtime, _, err := preparePayload(Endpoint{BodyMode: "original", Rules: rules}, []byte(`{"items":["a","b","c"]}`), "application/json", nil)
	if err != nil || string(runtime) != result.Body {
		t.Fatal(string(runtime), err)
	}
}

func TestRuleMetadataCopyAndEmptyStop(t *testing.T) {
	metadata := json.RawMessage(`{"items":[{"ip":"a"},{"ip":"b"}]}`)
	original := string(metadata)
	rules := &RuleSet{Version: 1, Blocks: []RuleBlock{
		rb("filter", "pass", RuleTarget{Kind: "array", Source: "metadatas", Pointer: "/items"}, rc("eq", rf("item", "/ip"), rl(`"z"`))),
		rb("later", "pass", RuleTarget{Kind: "request"}, rc("exists", rf("body", ""), nil)),
	}}
	result, err := evaluateRuleSet(context.Background(), rules, []byte(`{}`), metadata, true)
	if err != nil || result.Status != "skipped" || result.Trace[1].Status != "not_evaluated" {
		t.Fatal(result, err)
	}
	if string(metadata) != original {
		t.Fatal("mutated registered metadata")
	}
	if !reflect.DeepEqual(rjson(t, string(result.Metadatas)), rjson(t, `{"items":[]}`)) {
		t.Fatal(string(result.Metadatas))
	}
}

func TestRuleGroupsMissingAndTypes(t *testing.T) {
	tests := []struct {
		name string
		node *RuleNode
		pass bool
		bad  bool
	}{
		{"either field", &RuleNode{Kind: "group", Operator: "or", Children: []*RuleNode{rc("eq", rf("body", "/action"), rf("body", "/customer")), rc("eq", rf("body", "/action"), rf("metadatas", "/todo"))}}, true, false},
		{"missing equals empty", rc("eq", rf("body", "/absent"), rl(`[]`)), true, false},
		{"missing in", rc("in", rf("body", "/action"), rf("metadatas", "/absent")), false, false},
		{"missing not in", rc("not_in", rf("body", "/action"), rf("metadatas", "/absent")), true, false},
		{"typed equality", rc("eq", rl(`1`), rl(`"1"`)), false, false},
		{"typed numeric", rc("gt", rl(`"2"`), rl(`1`)), false, true},
		{"structural", rc("in", rl(`{"a":1,"b":2}`), rl(`[{"b":2,"a":1}]`)), true, false},
		{"short circuit", &RuleNode{Kind: "group", Operator: "or", Children: []*RuleNode{rc("exists", rf("body", ""), nil), rc("gt", rl(`"2"`), rl(`1`))}}, true, false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			rules := &RuleSet{Version: 1, Blocks: []RuleBlock{rb("test", "pass", RuleTarget{Kind: "request"}, tc.node)}}
			result, err := evaluateRuleSet(context.Background(), rules, []byte(`{"action":"run","customer":"other"}`), json.RawMessage(`{"todo":"run"}`), true)
			if tc.bad {
				if !errors.Is(err, ErrPayload) || result.Status != "error" {
					t.Fatal(result, err)
				}
				return
			}
			if err != nil || (result.Status == "pass") != tc.pass {
				t.Fatal(result, err)
			}
		})
	}
}

func TestRulePreviewToggleAndLegacyCompatibility(t *testing.T) {
	rules := &RuleSet{Version: 1, Blocks: []RuleBlock{rb("no", "pass", RuleTarget{Kind: "request"}, rc("eq", rl(`1`), rl(`2`)))}}
	raw, _ := json.Marshal(rules)
	input := PreviewRequest{UpdateRequest: UpdateRequest{BodyMode: "original", DestinationMethod: "POST", Rules: raw}, SampleBody: `{"a":1}`, ContentType: "application/json"}
	service := &Service{}
	result, err := service.Preview(context.Background(), input)
	if err != nil || result.Status != "skipped" {
		t.Fatal(result, err)
	}
	off := false
	input.ApplyRuleResult = &off
	result, err = service.Preview(context.Background(), input)
	if err != nil || result.Status != "ready" || result.Body != input.SampleBody || result.RuleResult.Status != "skipped" || result.MappingSource != "original" {
		t.Fatal(result, err)
	}
	legacy := legacyRuleSet([]Condition{{Field: "missing", Equals: json.RawMessage(`[]`)}})
	evaluated, err := evaluateRuleSet(context.Background(), legacy, []byte(`{}`), nil, false)
	if err != nil || evaluated.Status != "skipped" {
		t.Fatal(evaluated, err)
	}
}

func TestRuleValidationDisabledAndCancelled(t *testing.T) {
	for _, raw := range []string{`null`, `{"version":2,"blocks":[]}`, `{"version":1,"blocks":[],"unknown":1}`} {
		if _, err := decodeRuleSet([]byte(raw), nil); err == nil {
			t.Fatal(raw)
		}
	}
	rules := &RuleSet{Version: 1, Blocks: []RuleBlock{rb("one", "pass", RuleTarget{Kind: "request"}, rc("exists", rf("body", ""), nil))}}
	disabled := false
	rules.Blocks[0].Enabled = &disabled
	result, err := evaluateRuleSet(context.Background(), rules, []byte("arbitrary text"), nil, true)
	if err != nil || result.Body != "arbitrary text" {
		t.Fatal(result, err)
	}
	rules.Blocks[0].Enabled = nil
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err = evaluateRuleSet(ctx, rules, []byte(`{}`), nil, true); !errors.Is(err, ErrPayload) {
		t.Fatal(err)
	}
	result, err = evaluateRuleSet(context.Background(), rules, []byte("invalid"), nil, true)
	if err == nil || result.Status != "error" {
		t.Fatal(result, err)
	}
}
