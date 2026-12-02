package webhook

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"testing"
)

func TestJSONCSource(t *testing.T) {
	source := `{
  // ignore {{not.a.variable}} in comments
  "blockip":"{{body.ip}}",
  /* preserve this note */
  "url":"https://example.com/a//b",
  "text":"/* literal */"
 } // end`
	clean, preserved, err := normalizeSource("template", nil, source)
	if err != nil || preserved != source || !json.Valid(clean) {
		t.Fatal("valid JSONC rejected or source changed")
	}
	mode, template, conditions, err := normalizeRules("template", clean, nil)
	if err != nil {
		t.Fatal(err)
	}
	result, _, err := preparePayload(Endpoint{BodyMode: mode, BodyTemplate: template, Conditions: conditions}, []byte(`{"ip":["192.168.3.100","10.0.100.2"]}`), "application/json")
	if err != nil {
		t.Fatal(err)
	}
	var value map[string]any
	if json.Unmarshal(result, &value) != nil {
		t.Fatal("outbound payload is not valid JSON")
	}
	if !reflect.DeepEqual(value["blockip"], []any{"192.168.3.100", "10.0.100.2"}) || value["url"] != "https://example.com/a//b" || value["text"] != "/* literal */" {
		t.Fatalf("unexpected outbound JSON: %s", result)
	}
	if strings.Contains(string(result), "preserve this note") {
		t.Fatal("comment sent to destination")
	}
	service := NewService(&testStore{})
	preview, err := service.Preview(context.Background(), PreviewRequest{UpdateRequest: UpdateRequest{BodyMode: "template", BodyTemplateSource: source, DestinationMethod: "POST"}, SampleBody: `{"ip":["192.168.3.100","10.0.100.2"]}`, ContentType: "application/json"})
	if err != nil || preview.Body != string(result) {
		t.Fatal("JSONC preview does not match real payload")
	}
}

func TestInvalidJSONCSource(t *testing.T) {
	for _, source := range []string{`{x:1}`, `{"x":1,}`, `{"x":/* unclosed`, `{"x":{{body.ip}}}`, `// no JSON`, strings.Repeat(" ", 32769)} {
		if _, _, err := normalizeSource("template", nil, source); !errors.Is(err, ErrInvalid) {
			t.Fatalf("accepted invalid source %q", source[:min(len(source), 80)])
		}
	}
	clean, _, err := normalizeSource("template", nil, `{"escaped":"\"//still string", "n":1/*comment*/,"b":true,"a":[null]}`)
	if err != nil || !json.Valid(clean) {
		t.Fatal("escaped string or typed value changed")
	}
	clean, _, err = normalizeSource("template", nil, "/*"+strings.Repeat("x", 10000)+"*/ {}")
	if err != nil || string(clean) != "{}" {
		t.Fatal("comments should not consume executable template budget")
	}
	if _, source, err := normalizeSource("original", nil, "unused"); err != nil || source != "" {
		t.Fatal("original mode retained unused source")
	}
}
