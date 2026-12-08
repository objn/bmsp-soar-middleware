package webhook

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
	"unicode/utf8"
)

type Store interface {
	List(context.Context) ([]Endpoint, error)
	Create(context.Context, CreateRequest, string) (Endpoint, error)
	FindByToken(context.Context, string, string) (Endpoint, error)
	Update(context.Context, string, UpdateRequest) (Endpoint, error)
	Delete(context.Context, string) error
	SaveSample(context.Context, string, string, string, []byte, string) error
	GetSample(context.Context, string) (Sample, error)
}

type Service struct {
	store    Store
	client   *http.Client
	captures captureSessions
}

func NewService(store Store) *Service {
	return &Service{store: store, captures: captureSessions{items: map[string]CaptureState{}}, client: &http.Client{
		Timeout:       8 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}}
}

func tokenHash(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}
func validToken(token string) bool {
	data, err := hex.DecodeString(token)
	return err == nil && (len(data) == 16 || len(data) == 32)
}

func validDestination(name, destination string) bool {
	u, err := url.Parse(destination)
	return strings.TrimSpace(name) != "" && utf8.RuneCountInString(name) <= 120 && len(destination) <= 2048 && err == nil && u.Hostname() != "" && (u.Scheme == "http" || u.Scheme == "https") && u.User == nil && u.Fragment == ""
}

func (s *Service) List(ctx context.Context) ([]Endpoint, error) { return s.store.List(ctx) }
func (s *Service) Create(ctx context.Context, input CreateRequest) (Endpoint, error) {
	input.CaptureOnly = false
	if _, err := decodeRuleSet(input.Rules, input.Conditions); err != nil {
		return Endpoint{}, err
	}
	if input.MetadataTemplateID != "" && !validID(input.MetadataTemplateID) {
		return Endpoint{}, ErrInvalid
	}
	if input.Token == "" {
		data := make([]byte, 16)
		if _, err := rand.Read(data); err != nil {
			return Endpoint{}, err
		}
		input.Token = hex.EncodeToString(data)
	}
	input.Name = strings.TrimSpace(input.Name)
	input.DestinationURL = strings.TrimSpace(input.DestinationURL)
	input.DestinationMethod = normalizeMethod(input.DestinationMethod)
	var err error
	input.BodyTemplate, input.BodyTemplateSource, err = normalizeSource(input.BodyMode, input.BodyTemplate, input.BodyTemplateSource)
	if err != nil {
		return Endpoint{}, err
	}
	input.BodyMode, input.BodyTemplate, input.Conditions, err = normalizeRules(input.BodyMode, input.BodyTemplate, input.Conditions)
	if err != nil {
		return Endpoint{}, err
	}
	if !validDestination(input.Name, input.DestinationURL) || !validToken(input.Token) || input.DestinationMethod == "" || utf8.RuneCountInString(input.Description) > 2000 {
		return Endpoint{}, ErrInvalid
	}
	if err := s.guardToken(ctx, input.Token); err != nil {
		return Endpoint{}, err
	}
	item, err := s.store.Create(ctx, input, input.Token)
	if err == nil {
		if state, captureErr := s.CaptureState(input.Token); captureErr == nil && state.Sample != nil {
			_ = s.recordSample(ctx, item.ID, state.Sample.Method, state.Sample.ContentType, []byte(state.Sample.Body), input.Token, state.Sample)
		}
	}
	if err == nil {
		s.StopCapture(input.Token)
	}
	return item, err
}
func (s *Service) Update(ctx context.Context, id string, input UpdateRequest) (Endpoint, error) {
	input.CaptureOnly = false
	if _, err := decodeRuleSet(input.Rules, input.Conditions); err != nil {
		return Endpoint{}, err
	}
	if input.MetadataTemplateID != nil && *input.MetadataTemplateID != "" && !validID(*input.MetadataTemplateID) {
		return Endpoint{}, ErrInvalid
	}
	if input.Token != "" && !validToken(input.Token) {
		return Endpoint{}, ErrInvalid
	}
	if input.Token != "" {
		if err := s.guardToken(ctx, input.Token); err != nil {
			return Endpoint{}, err
		}
	}
	input.Name = strings.TrimSpace(input.Name)
	input.DestinationURL = strings.TrimSpace(input.DestinationURL)
	input.DestinationMethod = normalizeMethod(input.DestinationMethod)
	var err error
	input.BodyTemplate, input.BodyTemplateSource, err = normalizeSource(input.BodyMode, input.BodyTemplate, input.BodyTemplateSource)
	if err != nil {
		return Endpoint{}, err
	}
	input.BodyMode, input.BodyTemplate, input.Conditions, err = normalizeRules(input.BodyMode, input.BodyTemplate, input.Conditions)
	if err != nil {
		return Endpoint{}, err
	}
	if !validID(id) || !validDestination(input.Name, input.DestinationURL) || input.DestinationMethod == "" || utf8.RuneCountInString(input.Description) > 2000 {
		return Endpoint{}, ErrInvalid
	}
	item, err := s.store.Update(ctx, id, input)
	if err == nil {
		s.StopCapture(item.Token)
	}
	return item, err
}
func (s *Service) Delete(ctx context.Context, id string) error {
	if !validID(id) {
		return ErrInvalid
	}
	return s.store.Delete(ctx, id)
}
func (s *Service) Authenticate(ctx context.Context, token string) (Endpoint, error) {
	if !validToken(token) {
		return Endpoint{}, ErrToken
	}
	return s.store.FindByToken(ctx, token, tokenHash(token))
}
func (s *Service) Forward(ctx context.Context, endpoint Endpoint, body []byte, contentType string, metadata ...json.RawMessage) error {
	req, err := prepareRequest(ctx, endpoint, body, contentType, metadata...)
	if err != nil {
		return err
	}
	res, err := s.client.Do(req)
	if err != nil {
		return ErrForward
	}
	defer res.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(res.Body, 64<<10))
	if res.StatusCode < 200 || res.StatusCode >= 300 {
		return ErrForward
	}
	return nil
}

func prepareRequest(ctx context.Context, endpoint Endpoint, body []byte, contentType string, metadata ...json.RawMessage) (*http.Request, error) {
	body, contentType, err := preparePayloadWithContext(ctx, endpoint, body, contentType, metadata...)
	if err != nil {
		return nil, err
	}
	method := normalizeMethod(endpoint.DestinationMethod)
	if method == "" {
		return nil, ErrForward
	}
	destination := endpoint.DestinationURL
	if method == http.MethodGet {
		var fields map[string]any
		if json.Unmarshal(body, &fields) != nil || fields == nil {
			return nil, ErrPayload
		}
		u, err := url.Parse(destination)
		if err != nil {
			return nil, ErrForward
		}
		query := u.Query()
		for key, value := range fields {
			values, repeated := value.([]any)
			if !repeated {
				values = []any{value}
			}
			for _, entry := range values {
				if text, ok := entry.(string); ok {
					query.Add(key, text)
				} else {
					encoded, _ := json.Marshal(entry)
					query.Add(key, string(encoded))
				}
			}
		}
		u.RawQuery = query.Encode()
		destination = u.String()
		body = nil
	}
	req, err := http.NewRequestWithContext(ctx, method, destination, bytes.NewReader(body))
	if err != nil {
		return nil, ErrForward
	}
	if contentType == "" {
		contentType = "application/octet-stream"
	}
	req.Header.Set("Content-Type", contentType)
	return req, nil
}

func (s *Service) Record(ctx context.Context, id string, method, contentType string, body []byte, token string) error {
	if len(body) > maxBodyBytes {
		return ErrPayload
	}
	return s.store.SaveSample(ctx, id, method, contentType, body, token)
}
func (s *Service) Sample(ctx context.Context, id string) (Sample, error) {
	if !validID(id) {
		return Sample{}, ErrInvalid
	}
	return s.store.GetSample(ctx, id)
}
func (s *Service) Preview(ctx context.Context, input PreviewRequest) (PreviewResult, error) {
	if len(input.SampleBody) > maxBodyBytes || len(input.Metadatas) > 0 && !validMetadata(input.Metadatas) {
		return PreviewResult{}, ErrInvalid
	}
	parsed, _, err := normalizeSource(input.BodyMode, input.BodyTemplate, input.BodyTemplateSource)
	if err != nil {
		return PreviewResult{}, err
	}
	mode, template, conditions, err := normalizeRules(input.BodyMode, parsed, input.Conditions)
	if err != nil {
		return PreviewResult{}, err
	}
	method := normalizeMethod(input.DestinationMethod)
	if method == "" || input.DestinationURL != "" && !validDestination("preview", input.DestinationURL) {
		return PreviewResult{}, ErrInvalid
	}
	rules, err := decodeRuleSet(input.Rules, input.Conditions)
	if err != nil {
		return PreviewResult{}, err
	}
	if rules == nil && len(conditions) > 0 {
		rules = legacyRuleSet(conditions)
	}
	evaluation, ruleErr := evaluateRuleSet(ctx, rules, []byte(input.SampleBody), input.Metadatas, true)
	apply := input.ApplyRuleResult == nil || *input.ApplyRuleResult
	source := "original"
	if apply {
		source = "filtered"
	}
	if ruleErr != nil && apply {
		return PreviewResult{}, ruleErr
	}
	if apply && evaluation.Status == "skipped" {
		return PreviewResult{Status: "skipped", Method: method, URL: input.DestinationURL, RuleResult: &evaluation, MappingSource: source}, nil
	}
	sample, meta := input.SampleBody, input.Metadatas
	if apply {
		sample = evaluation.Body
		meta = evaluation.Metadatas
	}
	req, err := prepareRequest(ctx, Endpoint{BodyMode: mode, BodyTemplate: template, DestinationMethod: method, DestinationURL: input.DestinationURL}, []byte(sample), input.ContentType, meta)
	if err == ErrSkipped {
		return PreviewResult{Status: "skipped", Method: method, URL: input.DestinationURL}, nil
	}
	if err != nil {
		return PreviewResult{}, err
	}
	var body []byte
	if req.Body != nil {
		body, _ = io.ReadAll(req.Body)
		req.Body.Close()
	}
	return PreviewResult{RuleResult: &evaluation, MappingSource: source, Status: "ready", Method: method, URL: req.URL.String(), Body: string(body), ContentType: req.Header.Get("Content-Type")}, nil
}

func normalizeMethod(method string) string {
	method = strings.ToUpper(strings.TrimSpace(method))
	if method == "" {
		return http.MethodPost
	}
	switch method {
	case http.MethodGet, http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete:
		return method
	}
	return ""
}
