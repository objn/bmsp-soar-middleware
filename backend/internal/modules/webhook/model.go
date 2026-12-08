package webhook

import (
	"encoding/json"
	"errors"
	"regexp"
	"time"
)

var uuidPattern = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)

func validID(id string) bool { return uuidPattern.MatchString(id) }

var (
	ErrInvalid       = errors.New("invalid webhook configuration")
	ErrToken         = errors.New("invalid webhook token")
	ErrNotFound      = errors.New("webhook endpoint not found")
	ErrDuplicate     = errors.New("token already exists")
	ErrForward       = errors.New("webhook destination failed")
	ErrPayload       = errors.New("payload does not satisfy the configured body rules")
	ErrSkipped       = errors.New("webhook conditions did not match")
	ErrNoSample      = errors.New("no sample received yet")
	ErrCaptureLimit  = errors.New("too many active capture sessions")
	ErrCaptureMethod = errors.New("receive test is waiting for a different HTTP method")
)

type Endpoint struct {
	CustomerID         string           `json:"customer_id"`
	Rules              *RuleSet         `json:"rules,omitempty"`
	MetadataTemplateID string           `json:"metadata_template_id"`
	MetadataTemplate   *SessionTemplate `json:"metadata_template,omitempty"`
	TokenKey           string           `json:"token_key"`
	ID                 string           `json:"id"`
	Name               string           `json:"name"`
	Description        string           `json:"description"`
	DestinationURL     string           `json:"destination_url"`
	DestinationMethod  string           `json:"destination_method"`
	BodyMode           string           `json:"body_mode"`
	BodyTemplate       json.RawMessage  `json:"body_template"`
	BodyTemplateSource string           `json:"body_template_source,omitempty"`
	Conditions         []Condition      `json:"conditions"`
	CreatedAt          time.Time        `json:"created_at"`
	CaptureOnly        bool             `json:"capture_only"`
	Token              string           `json:"token"`
}

type CreateRequest struct {
	Rules              json.RawMessage `json:"rules,omitempty"`
	MetadataTemplateID string          `json:"metadata_template_id"`
	Name               string          `json:"name"`
	Description        string          `json:"description"`
	DestinationURL     string          `json:"destination_url"`
	DestinationMethod  string          `json:"destination_method"`
	BodyMode           string          `json:"body_mode"`
	BodyTemplate       json.RawMessage `json:"body_template"`
	BodyTemplateSource string          `json:"body_template_source,omitempty"`
	Conditions         []Condition     `json:"conditions"`
	Token              string          `json:"token"`
	CaptureOnly        bool            `json:"capture_only"`
}

type UpdateRequest struct {
	Rules              json.RawMessage `json:"rules,omitempty"`
	MetadataTemplateID *string         `json:"metadata_template_id,omitempty"`
	Token              string          `json:"token,omitempty"`
	Name               string          `json:"name"`
	Description        string          `json:"description"`
	DestinationURL     string          `json:"destination_url"`
	DestinationMethod  string          `json:"destination_method"`
	BodyMode           string          `json:"body_mode"`
	BodyTemplate       json.RawMessage `json:"body_template"`
	BodyTemplateSource string          `json:"body_template_source,omitempty"`
	Conditions         []Condition     `json:"conditions"`
	CaptureOnly        bool            `json:"capture_only"`
}

type Sample struct {
	Session     string          `json:"session,omitempty"`
	Metadatas   json.RawMessage `json:"metadatas,omitempty"`
	Method      string          `json:"method"`
	ContentType string          `json:"content_type"`
	Body        string          `json:"body"`
	ReceivedAt  time.Time       `json:"received_at"`
}

type PreviewRequest struct {
	UpdateRequest
	ApplyRuleResult *bool           `json:"apply_rule_result,omitempty"`
	Metadatas       json.RawMessage `json:"metadatas,omitempty"`
	SampleBody      string          `json:"sample_body"`
	ContentType     string          `json:"content_type"`
}
type PreviewResult struct {
	RuleResult    *RuleResult `json:"rule_result,omitempty"`
	MappingSource string      `json:"mapping_source,omitempty"`
	Status        string      `json:"status"`
	Method        string      `json:"method"`
	URL           string      `json:"url"`
	Body          string      `json:"body"`
	ContentType   string      `json:"content_type"`
}

type Condition struct {
	Field  string          `json:"field"`
	Equals json.RawMessage `json:"equals"`
}
