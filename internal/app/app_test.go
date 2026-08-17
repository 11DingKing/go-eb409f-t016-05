package app

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"microgrid-dispatch/internal/config"
	"microgrid-dispatch/internal/domain"
)

// appFromConfigFile writes the given JSON document to a temporary config file,
// loads it, and assembles the service from the result.
func appFromConfigFile(t *testing.T, document string) *App {
	t.Helper()
	path := filepath.Join(t.TempDir(), "config.json")
	if err := os.WriteFile(path, []byte(document), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg, err := config.Load(path)
	if err != nil {
		t.Fatalf("load config %s: %v", path, err)
	}
	a, err := New(cfg)
	if err != nil {
		t.Fatalf("new app: %v", err)
	}
	return a
}

func postTask(t *testing.T, a *App, body string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, "/tasks", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	a.Handler().ServeHTTP(rec, req)
	return rec
}

const taskBody = `{"id":"cfg-1","team":"team-1","cabin":"cabin-A","power_kw":12.5,"deadline":"2099-01-01T00:00:00Z"}`

// TestCreateTaskWithTunedConfigFile checks that a config file which only tunes
// the retry/scan knobs still accepts the documented default teams and cabins.
func TestCreateTaskWithTunedConfigFile(t *testing.T) {
	a := appFromConfigFile(t, `{"port": 58394, "retry_max_attempts": 5, "overdue_scan_sec": 10}`)
	rec := postTask(t, a, taskBody)
	if rec.Code != http.StatusCreated {
		t.Fatalf("expected 201 with a config file that only tunes retry/scan values, got %d: %s",
			rec.Code, rec.Body.String())
	}
	var got domain.Task
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatalf("decode task: %v", err)
	}
	if got.Team != "team-1" || got.Cabin != "cabin-A" || got.Status != domain.StatusPending {
		t.Fatalf("unexpected task: %+v", got)
	}
}

// TestCreateTaskWithEmptyConfigFile checks the same for an empty JSON document,
// which must behave like running with no config file at all.
func TestCreateTaskWithEmptyConfigFile(t *testing.T) {
	a := appFromConfigFile(t, `{}`)
	if rec := postTask(t, a, taskBody); rec.Code != http.StatusCreated {
		t.Fatalf("expected 201 with an empty config document, got %d: %s", rec.Code, rec.Body.String())
	}
}

// TestCreateTaskWithoutConfigFile is the contrast case: the built-in defaults.
func TestCreateTaskWithoutConfigFile(t *testing.T) {
	cfg, err := config.Load("")
	if err != nil {
		t.Fatalf("load default config: %v", err)
	}
	a, err := New(cfg)
	if err != nil {
		t.Fatalf("new app: %v", err)
	}
	if rec := postTask(t, a, taskBody); rec.Code != http.StatusCreated {
		t.Fatalf("expected 201 with the built-in defaults, got %d: %s", rec.Code, rec.Body.String())
	}
}

// TestCreateTaskRejectsUnknownRosterEntries checks the roster is still enforced
// when the config file lists its own teams and cabins.
func TestCreateTaskRejectsUnknownRosterEntries(t *testing.T) {
	a := appFromConfigFile(t, `{"teams": ["alpha"], "cabins": ["cabin-Z"]}`)
	if rec := postTask(t, a, taskBody); rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("expected 422 for a team outside the configured roster, got %d: %s",
			rec.Code, rec.Body.String())
	}
	body := `{"id":"cfg-2","team":"alpha","cabin":"cabin-Z","power_kw":3,"deadline":"2099-01-01T00:00:00Z"}`
	if rec := postTask(t, a, body); rec.Code != http.StatusCreated {
		t.Fatalf("expected 201 for the configured roster entry, got %d: %s", rec.Code, rec.Body.String())
	}
}
