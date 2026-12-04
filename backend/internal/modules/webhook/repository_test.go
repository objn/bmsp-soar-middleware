package webhook

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"testing"

	"bmsp-soar-middleware/internal/platform/database"
)

func TestTemplateSourcePersistence(t *testing.T) {
	raw := os.Getenv("DATABASE_TEST_URL")
	if raw == "" {
		t.Skip("set DATABASE_TEST_URL for template persistence integration test")
	}
	root, err := database.Open(raw)
	if err != nil {
		t.Fatal(err)
	}
	random := make([]byte, 12)
	rand.Read(random)
	schema := "bmsp_template_test_" + hex.EncodeToString(random)
	if _, err = root.Exec(`CREATE SCHEMA ` + schema); err != nil {
		t.Fatal(err)
	}
	parsed, _ := url.Parse(raw)
	q := parsed.Query()
	q.Set("search_path", schema)
	parsed.RawQuery = q.Encode()
	db, err := database.Open(parsed.String())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close(); root.Exec(`DROP SCHEMA ` + schema + ` CASCADE`); root.Close() })
	ctx := context.Background()
	if err = database.Migrate(ctx, db); err != nil {
		t.Fatal(err)
	}
	deliveries := make(chan string, 1)
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		deliveries <- string(body)
		w.WriteHeader(202)
	}))
	defer target.Close()
	source := "{\n // saved note\n \"ip\": \"{{body.ip}}\"\n}"
	service := NewService(NewRepository(db))
	item, err := service.Create(ctx, CreateRequest{Name: "Commented", DestinationURL: target.URL, BodyMode: "template", BodyTemplateSource: source})
	if err != nil || item.BodyTemplateSource != source {
		t.Fatalf("source not saved: %v", err)
	}
	if err = database.Migrate(ctx, db); err != nil {
		t.Fatal(err)
	}
	fresh := NewRepository(db)
	rows, err := fresh.List(ctx)
	if err != nil || len(rows) != 1 || rows[0].BodyTemplateSource != source {
		t.Fatalf("reloaded source mismatch: %v", err)
	}
	found, err := fresh.FindByToken(ctx, item.Token, tokenHash(item.Token))
	if err != nil || found.BodyTemplateSource != source {
		t.Fatal("token lookup source mismatch")
	}
	if err = service.Forward(ctx, found, []byte(`{"ip":["10.0.0.1","10.0.0.2"]}`), "application/json"); err != nil {
		t.Fatal(err)
	}
	if body := <-deliveries; body != `{"ip":["10.0.0.1","10.0.0.2"]}` {
		t.Fatalf("comments leaked or mapping failed: %s", body)
	}
	updatedSource := `{/* updated */"ip":"{{body.ip.0}}"}`
	item, err = service.Update(ctx, item.ID, UpdateRequest{Name: "Edited", DestinationURL: target.URL, BodyMode: "template", BodyTemplateSource: updatedSource})
	if err != nil || item.BodyTemplateSource != updatedSource {
		t.Fatal("comment update failed")
	}
	// A source write failure rolls back the parent insert as well.
	_, err = fresh.Create(ctx, CreateRequest{Name: "Rollback", DestinationURL: target.URL, Token: strings.Repeat("d", 32), BodyTemplateSource: strings.Repeat("x", 32769)}, strings.Repeat("d", 32))
	if err == nil {
		t.Fatal("oversized source accepted")
	}
	rows, err = fresh.List(ctx)
	if err != nil || len(rows) != 1 {
		t.Fatal("failed source write left an endpoint behind")
	}
	// Rules survive reloads and an omitted PATCH, and explicit empty blocks clear them.
	rules := &RuleSet{Version: 1, Blocks: []RuleBlock{rb("saved", "pass", RuleTarget{Kind: "request"}, rc("exists", rf("body", "/ip"), nil))}}
	ruleJSON, _ := json.Marshal(rules)
	update := UpdateRequest{Name: "With rules", DestinationURL: target.URL, BodyMode: "original", Rules: ruleJSON}
	item, err = service.Update(ctx, item.ID, update)
	if err != nil || item.Rules == nil {
		t.Fatalf("save rules: %+v %v", item, err)
	}
	found, err = fresh.FindByToken(ctx, item.Token, tokenHash(item.Token))
	if err != nil || found.Rules == nil || found.Rules.Blocks[0].ID != "saved" {
		t.Fatalf("reload rules: %+v %v", found, err)
	}
	update.Rules = nil
	item, err = service.Update(ctx, item.ID, update)
	if err != nil || item.Rules == nil || len(item.Rules.Blocks) != 1 {
		t.Fatalf("omission lost rules: %+v %v", item, err)
	}
	update.Rules = json.RawMessage(`{"version":1,"blocks":[]}`)
	item, err = service.Update(ctx, item.ID, update)
	if err != nil || item.Rules == nil || len(item.Rules.Blocks) != 0 {
		t.Fatalf("clear rules: %+v %v", item, err)
	}
	if err = service.Delete(ctx, item.ID); err != nil {
		t.Fatal(err)
	}
	var count int
	if err = db.QueryRow(`SELECT count(*) FROM bmsp_middleware_webhook_templates`).Scan(&count); err != nil || count != 0 {
		t.Fatal("source did not cascade with endpoint deletion")
	}
	if err = db.QueryRow(`SELECT count(*) FROM bmsp_middleware_endpoint_rules`).Scan(&count); err != nil || count != 0 {
		t.Fatal("rules did not cascade with endpoint deletion")
	}
}
