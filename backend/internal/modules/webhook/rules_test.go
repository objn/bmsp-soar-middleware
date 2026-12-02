package webhook

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
)

func TestBodyRules(t *testing.T) {
	body := []byte(`{"event":"alert","severity":"critical","count":5,"enabled":true,"user":{"name":"Ada"},"tags":["a","b"],"optional":null}`)
	for _, tc := range []struct {
		name, template, expected string
		conditions               []Condition
		want                     error
	}{
		{"typed fields", `{"text":"Event {{body.event}} / {{body.count}}","count":"{{body.count}}","active":"{{body.enabled}}","user":"{{body.user}}","tag":"{{body.tags.1}}","optional":"{{body.optional}}"}`, `{"text":"Event alert / 5","count":5,"active":true,"user":{"name":"Ada"},"tag":"b","optional":null}`, nil, nil},
		{"whole payload", `"{{body}}"`, string(body), nil, nil},
		{"matching conditions", `{"event":"{{body.event}}"}`, `{"event":"alert"}`, []Condition{{Field: "severity", Equals: json.RawMessage(`"critical"`)}, {Field: "count", Equals: json.RawMessage(`5`)}}, nil},
		{"condition mismatch", `{}`, "", []Condition{{Field: "severity", Equals: json.RawMessage(`"low"`)}}, ErrSkipped},
		{"missing filter field", `{}`, "", []Condition{{Field: "absent", Equals: json.RawMessage(`null`)}}, ErrSkipped},
		{"missing template field", `{"event":"{{body.absent}}"}`, "", nil, ErrPayload},
		{"object embedded in text", `{"text":"User {{body.user}}"}`, "", nil, ErrPayload},
	} {
		t.Run(tc.name, func(t *testing.T) {
			out, contentType, err := preparePayload(Endpoint{BodyMode: "template", BodyTemplate: json.RawMessage(tc.template), Conditions: tc.conditions}, body, "text/plain")
			if !errors.Is(err, tc.want) {
				t.Fatalf("got error %v, want %v", err, tc.want)
			}
			if tc.want != nil {
				return
			}
			var actual, expected any
			if json.Unmarshal(out, &actual) != nil || json.Unmarshal([]byte(tc.expected), &expected) != nil || !reflect.DeepEqual(actual, expected) || contentType != "application/json" {
				t.Fatalf("unexpected output: %s", out)
			}
		})
	}
}

func TestOriginalBodyAndLimits(t *testing.T) {
	body := []byte("unchanged raw body\n")
	out, contentType, err := preparePayload(Endpoint{BodyMode: "original"}, body, "text/plain")
	if err != nil || string(out) != string(body) || contentType != "text/plain" {
		t.Fatal("original body changed")
	}
	if _, _, err := preparePayload(Endpoint{Conditions: []Condition{{Field: "event", Equals: json.RawMessage(`"test"`)}}}, body, "text/plain"); !errors.Is(err, ErrPayload) {
		t.Fatal("non-JSON payload accepted with conditions")
	}
	largeBody, _ := json.Marshal(map[string]string{"text": strings.Repeat("x", maxBodyBytes/2+1)})
	if _, _, err := preparePayload(Endpoint{BodyMode: "template", BodyTemplate: json.RawMessage(`{"a":"{{body.text}}","b":"{{body.text}}"}`)}, largeBody, "application/json"); !errors.Is(err, ErrPayload) {
		t.Fatal("oversized template output accepted")
	}
}

func TestInvalidRuleConfigurations(t *testing.T) {
	for _, template := range []string{`{"x":"{{token}}"}`, `{"x":"{{body.x"}`, `{"{{body.x}}":"value"}`, `{not json}`} {
		if _, _, _, err := normalizeRules("template", json.RawMessage(template), nil); !errors.Is(err, ErrInvalid) {
			t.Fatalf("accepted invalid template %s", template)
		}
	}
	if _, _, _, err := normalizeRules("unknown", nil, nil); !errors.Is(err, ErrInvalid) {
		t.Fatal("accepted invalid mode")
	}
	if _, _, _, err := normalizeRules("original", nil, []Condition{{Field: "bad field", Equals: json.RawMessage(`1`)}}); !errors.Is(err, ErrInvalid) {
		t.Fatal("accepted invalid field")
	}
}

func TestConfiguredForwardMethods(t *testing.T) {
	for _, method := range []string{"GET", "POST", "PUT", "PATCH", "DELETE"} {
		t.Run(method, func(t *testing.T) {
			type delivery struct{ method, body, query string }
			seen := make(chan delivery, 1)
			target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				body, _ := io.ReadAll(r.Body)
				seen <- delivery{r.Method, string(body), r.URL.RawQuery}
				w.WriteHeader(202)
			}))
			defer target.Close()
			body := []byte(`{"event":"test","tags":["a","b"]}`)
			err := NewService(&testStore{}).Forward(context.Background(), Endpoint{DestinationURL: target.URL + "?fixed=yes", DestinationMethod: method}, body, "application/json")
			if err != nil {
				t.Fatal(err)
			}
			d := <-seen
			if d.method != method {
				t.Fatalf("wrong method %s", d.method)
			}
			if method == "GET" {
				if d.body != "" || !strings.Contains(d.query, "event=test") || !strings.Contains(d.query, "fixed=yes") || !strings.Contains(d.query, "tags=a") || !strings.Contains(d.query, "tags=b") {
					t.Fatalf("wrong GET output: %+v", d)
				}
			} else if d.body != string(body) || d.query != "fixed=yes" {
				t.Fatalf("wrong output: %+v", d)
			}
		})
	}
}
