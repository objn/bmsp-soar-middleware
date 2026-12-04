package webhook

import (
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestRuleDebugReturnsTraceWithoutServiceOrDestination(t *testing.T) {
	rules := &RuleSet{Version: 1, Blocks: []RuleBlock{rb("debug", "pass", RuleTarget{Kind: "request"}, rc("in", rf("body", "/ip"), rf("metadatas", "/blockip")))}}
	for _, tc := range []struct {
		meta   string
		status int
	}{{`{"blockip":["a"]}`, 200}, {`{"blockip":"invalid"}`, 422}} {
		payload, _ := json.Marshal(map[string]any{"rules": rules, "sample_body": `{"ip":"a"}`, "metadatas": json.RawMessage(tc.meta)})
		request := httptest.NewRequest("POST", "/api/v1/webhook-rule-preview", strings.NewReader(string(payload)))
		response := httptest.NewRecorder()
		(&Handler{}).RulePreview(response, request)
		if response.Code != tc.status || !strings.Contains(response.Body.String(), `"trace"`) {
			t.Fatal(response.Code, response.Body.String())
		}
	}
	for _, raw := range []string{`{"rules":null}`, `{"unknown":1}`, `{} {}`} {
		response := httptest.NewRecorder()
		(&Handler{}).RulePreview(response, httptest.NewRequest("POST", "/", strings.NewReader(raw)))
		if response.Code != 400 {
			t.Fatal(raw, response.Code)
		}
	}
}
