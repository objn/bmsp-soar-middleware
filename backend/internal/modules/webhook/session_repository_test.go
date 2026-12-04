package webhook

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/url"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"bmsp-soar-middleware/internal/platform/database"
)

func TestSessionPersistenceAndSoftRelations(t *testing.T) {
	raw := os.Getenv("DATABASE_TEST_URL")
	if raw == "" {
		t.Skip("set DATABASE_TEST_URL for session persistence integration tests")
	}
	root, err := database.Open(raw)
	if err != nil {
		t.Fatal(err)
	}
	random := make([]byte, 12)
	if _, err = rand.Read(random); err != nil {
		t.Fatal(err)
	}
	schema := "bmsp_session_test_" + hex.EncodeToString(random)
	if _, err = root.Exec(`CREATE SCHEMA ` + schema); err != nil {
		root.Close()
		t.Fatal(err)
	}
	parsed, err := url.Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	query := parsed.Query()
	query.Set("search_path", schema)
	parsed.RawQuery = query.Encode()
	db, err := database.Open(parsed.String())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close(); root.Exec(`DROP SCHEMA ` + schema + ` CASCADE`); root.Close() })
	ctx := context.Background()
	if err = database.Migrate(ctx, db); err != nil {
		t.Fatal(err)
	}
	repo := NewRepository(db)
	service := NewService(repo)
	endpoint, err := service.Create(ctx, CreateRequest{Name: "Session test", Token: strings.Repeat("a", 32), DestinationURL: "https://example.com", BodyMode: "original"})
	if err != nil {
		t.Fatal(err)
	}
	key, err := service.sessionKey(ctx, endpoint.Token, false)
	if err != nil {
		t.Fatal(err)
	}
	metadata := json.RawMessage(`{"customer":"Acme","nested":{"ids":[1,2]}}`)
	session, err := repo.CreateSession(ctx, key, metadata)
	if err != nil || !validID(session.Session) {
		t.Fatalf("create session: %+v %v", session, err)
	}
	second, err := repo.CreateSession(ctx, key, json.RawMessage(`{}`))
	if err != nil || second.Session == session.Session {
		t.Fatal("session UUIDs must be unique")
	}
	template, err := repo.SaveSessionTemplate(ctx, "", "Customer", metadata)
	if err != nil {
		t.Fatal(err)
	}
	otherTemplate, err := repo.SaveSessionTemplate(ctx, "", "Other", json.RawMessage(`{}`))
	if err != nil {
		t.Fatal(err)
	}
	if _, err = repo.SaveSessionTemplate(ctx, template.ID, "Updated", metadata); err != nil {
		t.Fatal(err)
	}
	selectedID := template.ID
	selected, err := service.Update(ctx, endpoint.ID, UpdateRequest{Name: endpoint.Name, DestinationURL: endpoint.DestinationURL, MetadataTemplateID: &selectedID})
	if err != nil || selected.MetadataTemplateID != selectedID || selected.MetadataTemplate == nil {
		t.Fatalf("webhook template selection failed: %+v %v", selected, err)
	}
	shared, err := service.Create(ctx, CreateRequest{Name: "Another webhook", DestinationURL: endpoint.DestinationURL, MetadataTemplateID: selectedID})
	if err != nil || shared.MetadataTemplateID != selectedID {
		t.Fatalf("template cannot be shared: %+v %v", shared, err)
	}
	if _, err = service.resolveSession(ctx, shared.Token, second.Session); err != ErrSessionNotFound {
		t.Fatal("shared template permitted cross-token session")
	}
	if err = database.Migrate(ctx, db); err != nil {
		t.Fatal(err)
	}
	reloaded, err := service.Authenticate(ctx, endpoint.Token)
	if err != nil || reloaded.MetadataTemplateID != selectedID || reloaded.MetadataTemplate == nil || reloaded.MetadataTemplate.Name != "Updated" {
		t.Fatalf("selection not persisted: %+v %v", reloaded, err)
	}
	// An omitted field preserves selection for older API callers; an empty value clears it.
	preserved, err := service.Update(ctx, endpoint.ID, UpdateRequest{Name: endpoint.Name, DestinationURL: endpoint.DestinationURL})
	if err != nil || preserved.MetadataTemplateID != selectedID {
		t.Fatal("omitted metadata selection was cleared")
	}
	empty := ""
	cleared, err := service.Update(ctx, shared.ID, UpdateRequest{Name: shared.Name, DestinationURL: shared.DestinationURL, MetadataTemplateID: &empty})
	if err != nil || cleared.MetadataTemplate != nil || cleared.MetadataTemplateID != "" {
		t.Fatal("explicitly clearing metadata template failed")
	}
	fresh := NewRepository(db)
	sessions, err := fresh.ListSessions(ctx, key)
	if err != nil || len(sessions) != 2 {
		t.Fatalf("sessions not persisted: %+v %v", sessions, err)
	}
	templates, err := fresh.ListSessionTemplates(ctx)
	if err != nil || len(templates) != 2 {
		t.Fatalf("templates not persisted: %+v %v", templates, err)
	}
	if _, err = fresh.GetSession(ctx, tokenHash("other"), session.Session); err != ErrSessionNotFound {
		t.Fatal("cross-token session read allowed")
	}
	reservation, err := fresh.ReserveSession(ctx, key, second.Session)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = fresh.UpdateSession(ctx, second.Session, json.RawMessage(`{"changed":true}`), nil); !errors.Is(err, ErrSessionBusy) {
		t.Fatal("editing a reserved session must fail", err)
	}
	if err = fresh.FinishSession(ctx, reservation.ReservationID, true); err != nil {
		t.Fatal(err)
	}
	limit := int64(5)
	updated, err := fresh.UpdateSession(ctx, second.Session, json.RawMessage(`{"changed":true}`), &SessionPolicy{ExpirationMode: "max_uses", MaxUses: &limit})
	if err != nil || updated.UseCount != 1 || updated.TokenKey != key || updated.Session != second.Session || !updated.CreatedAt.Equal(second.CreatedAt) || updated.Status != "active" {
		t.Fatal(updated, err)
	}
	restored, err := NewRepository(db).GetSession(ctx, key, second.Session)
	if err != nil || restored.UseCount != 1 || restored.MaxUses == nil || *restored.MaxUses != 5 || rjson(t, string(restored.Metadatas)).(map[string]any)["changed"] != true {
		t.Fatal(restored, err)
	}
	sample := &Sample{Session: session.Session, Metadatas: metadata}
	if err = fresh.SaveSampleWithSession(ctx, endpoint.ID, "POST", "application/json", []byte(`{"event":"first"}`), endpoint.Token, sample); err != nil {
		t.Fatal(err)
	}
	// Updating the template must not update the already registered session.
	if err = fresh.DeleteSessionTemplate(ctx, template.ID); err != nil {
		t.Fatal(err)
	}
	unlinked, lookupErr := service.Authenticate(ctx, endpoint.Token)
	if lookupErr != nil || unlinked.MetadataTemplateID != "" || unlinked.MetadataTemplate != nil {
		t.Fatal("deleted template remains selected")
	}
	stored, err := fresh.GetSession(ctx, key, session.Session)
	if err != nil || !strings.Contains(string(stored.Metadatas), "Acme") {
		t.Fatal("deleting template changed session")
	}
	if err = fresh.DeleteSession(ctx, session.Session); err != nil {
		t.Fatal(err)
	}
	snapshot, err := fresh.GetSample(ctx, endpoint.ID)
	if err != nil || snapshot.Session != session.Session || !strings.Contains(string(snapshot.Metadatas), "Acme") {
		t.Fatalf("snapshot lost after deletion: %+v %v", snapshot, err)
	}
	if err = fresh.SaveSample(ctx, endpoint.ID, "GET", "application/json", []byte(`{"event":"plain"}`), endpoint.Token); err != nil {
		t.Fatal(err)
	}
	snapshot, err = fresh.GetSample(ctx, endpoint.ID)
	if err != nil || snapshot.Session != "" || len(snapshot.Metadatas) != 0 {
		t.Fatalf("old context not cleared: %+v %v", snapshot, err)
	}
	// Rotating a token isolates old records but preserves them for management.
	_, err = service.Update(ctx, endpoint.ID, UpdateRequest{Name: endpoint.Name, DestinationURL: endpoint.DestinationURL, Token: strings.Repeat("b", 32)})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = service.resolveSession(ctx, strings.Repeat("b", 32), second.Session); err != ErrSessionNotFound {
		t.Fatalf("token rotation reused old session: %v", err)
	}
	if err = service.Delete(ctx, endpoint.ID); err != nil {
		t.Fatal(err)
	}
	if _, err = fresh.GetSession(ctx, key, second.Session); err != nil {
		t.Fatalf("endpoint deletion cascaded session: %v", err)
	}
	templates, err = fresh.ListSessionTemplates(ctx)
	if err != nil || len(templates) != 1 || templates[0].ID != otherTemplate.ID {
		t.Fatal("endpoint deletion cascaded templates")
	}
	// Legacy hashed tokens keep the same session relation when SaveSample remembers the raw token.
	legacyToken := strings.Repeat("d", 32)
	var legacyID string
	if err = db.QueryRow(`INSERT INTO bmsp_middleware_webhook_endpoints(name,token_hash) VALUES('Legacy',$1) RETURNING id`, tokenHash(legacyToken)).Scan(&legacyID); err != nil {
		t.Fatal(err)
	}
	legacyKey, err := service.sessionKey(ctx, legacyToken, false)
	if err != nil {
		t.Fatal(err)
	}
	legacySession, err := fresh.CreateSession(ctx, legacyKey, metadata)
	if err != nil {
		t.Fatal(err)
	}
	if err = fresh.SaveSample(ctx, legacyID, "POST", "application/json", []byte(`{}`), legacyToken); err != nil {
		t.Fatal(err)
	}
	recalledKey, err := service.sessionKey(ctx, legacyToken, false)
	if err != nil || recalledKey != legacyKey {
		t.Fatalf("legacy token relation changed: %s %s %v", legacyKey, recalledKey, err)
	}
	if _, err = service.Update(ctx, legacyID, UpdateRequest{Name: "Legacy updated", DestinationURL: "https://example.com", Token: legacyToken}); err != nil {
		t.Fatal(err)
	}
	if _, err = service.resolveSession(ctx, legacyToken, legacySession.Session); err != nil {
		t.Fatalf("legacy session lost: %v", err)
	}
	// Token keys are soft references even before an endpoint has been saved.
	if _, err = fresh.CreateSession(ctx, tokenHash(strings.Repeat("c", 32)), metadata); err != nil {
		t.Fatalf("soft relation unexpectedly requires endpoint FK: %v", err)
	}
	// A failed request releases its reservation. Stale reservations recover after a crash.
	oneUse, _ := normalizeSessionPolicy(SessionPolicy{ExpirationMode: "single_use"}, time.Now())
	retryable, err := fresh.CreateSession(ctx, legacyKey, metadata, oneUse)
	if err != nil {
		t.Fatal(err)
	}
	held, err := fresh.ReserveSession(ctx, legacyKey, retryable.Session)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = fresh.ReserveSession(ctx, legacyKey, retryable.Session); !errors.Is(err, ErrSessionBusy) {
		t.Fatal("SQL pending slot not reserved")
	}
	if err = fresh.FinishSession(ctx, held.ReservationID, false); err != nil {
		t.Fatal(err)
	}
	held, err = fresh.ReserveSession(ctx, legacyKey, retryable.Session)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = db.Exec(`UPDATE bmsp_middleware_session_reservations SET expires_at=NOW()-INTERVAL '1 second' WHERE id=$1`, held.ReservationID); err != nil {
		t.Fatal(err)
	}
	recovered, err := fresh.ReserveSession(ctx, legacyKey, retryable.Session)
	if err != nil {
		t.Fatal(err)
	}
	if err = fresh.FinishSession(ctx, held.ReservationID, true); err != nil {
		t.Fatal(err)
	}
	if err = fresh.FinishSession(ctx, recovered.ReservationID, true); err != nil {
		t.Fatal(err)
	}
	finished, err := fresh.GetSession(ctx, legacyKey, retryable.Session)
	if err != nil || finished.UseCount != 1 {
		t.Fatal("SQL release or lease recovery changed successful-use count")
	}
	// Policies are persisted and updates cannot admit more concurrent uses than allowed.
	for _, limit := range []int64{1, 5} {
		mode := "max_uses"
		if limit == 1 {
			mode = "single_use"
		}
		limited, err := fresh.CreateSession(ctx, legacyKey, metadata, SessionPolicy{ExpirationMode: mode, MaxUses: &limit})
		if err != nil {
			t.Fatal(err)
		}
		var admitted atomic.Int64
		var workers sync.WaitGroup
		for i := 0; i < 24; i++ {
			workers.Add(1)
			go func() {
				defer workers.Done()
				reserved, err := fresh.ReserveSession(ctx, legacyKey, limited.Session)
				if err == nil {
					err = fresh.FinishSession(ctx, reserved.ReservationID, true)
				}
				if err == nil {
					admitted.Add(1)
				} else if !errors.Is(err, ErrSessionInactive) && !errors.Is(err, ErrSessionBusy) {
					t.Errorf("consume: %v", err)
				}
			}()
		}
		workers.Wait()
		if admitted.Load() != limit {
			t.Fatalf("SQL usage race: %d accepted for %d", admitted.Load(), limit)
		}
		persisted, err := NewRepository(db).GetSession(ctx, legacyKey, limited.Session)
		if err != nil || persisted.UseCount != limit || persisted.Status != "exhausted" {
			t.Fatalf("policy counter not persisted: %+v %v", persisted, err)
		}
	}
	future := time.Now().Add(time.Hour)
	timed, err := fresh.CreateSession(ctx, legacyKey, metadata, SessionPolicy{ExpirationMode: "expires_at", ExpiresAt: &future})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = db.Exec(`UPDATE bmsp_middleware_session_limits SET expires_at=NOW()-INTERVAL '1 second' WHERE session_id=$1`, timed.Session); err != nil {
		t.Fatal(err)
	}
	if _, err = fresh.ReserveSession(ctx, legacyKey, timed.Session); !errors.Is(err, ErrSessionInactive) {
		t.Fatalf("SQL accepted expired session: %v", err)
	}
	var oldUUID string
	if err = db.QueryRow(`INSERT INTO bmsp_middleware_webhook_sessions(token_key,metadatas) VALUES($1,'{}') RETURNING id`, legacyKey).Scan(&oldUUID); err != nil {
		t.Fatal(err)
	}
	old, err := fresh.GetSession(ctx, legacyKey, oldUUID)
	if err != nil || old.ExpirationMode != "unlimited" {
		t.Fatal("legacy session default changed")
	}
	old, err = fresh.ReserveSession(ctx, legacyKey, oldUUID)
	if err == nil {
		err = fresh.FinishSession(ctx, old.ReservationID, true)
	}
	if err == nil {
		err = fresh.FinishSession(ctx, old.ReservationID, true)
	}
	if err == nil {
		old, err = fresh.GetSession(ctx, legacyKey, oldUUID)
	}
	if err != nil || old.UseCount != 1 || old.Status != "active" {
		t.Fatalf("legacy consume: %+v %v", old, err)
	}
	if err = database.Migrate(ctx, db); err != nil {
		t.Fatal(err)
	}
	old, err = fresh.GetSession(ctx, legacyKey, oldUUID)
	if err != nil || old.UseCount != 1 {
		t.Fatal("migration reset use counts")
	}

}
