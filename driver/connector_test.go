package driver

import (
	"context"
	"database/sql"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"golang.org/x/oauth2"
	"google.golang.org/api/option"
)

// fakeBigQuery answers jobs.query with one INTEGER row and records each request's Authorization
// header.
type fakeBigQuery struct {
	mu             sync.Mutex
	authorizations []string
	projects       []string
}

func (f *fakeBigQuery) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	f.authorizations = append(f.authorizations, r.Header.Get("Authorization"))
	f.mu.Unlock()
	_, _ = io.Copy(io.Discard, r.Body)

	parts := strings.SplitN(r.URL.Path, "/projects/", 2)
	if len(parts) != 2 || r.Method != http.MethodPost || !strings.HasSuffix(r.URL.Path, "/queries") {
		http.Error(w, "not served: "+r.Method+" "+r.URL.Path, http.StatusNotImplemented)
		return
	}
	project := strings.Split(parts[1], "/")[0]
	f.mu.Lock()
	f.projects = append(f.projects, project)
	f.mu.Unlock()

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{
		"kind":         "bigquery#queryResponse",
		"jobReference": map[string]any{"projectId": project, "jobId": "job-1", "location": "US"},
		"jobComplete":  true,
		"schema":       map[string]any{"fields": []any{map[string]any{"name": "one", "type": "INTEGER", "mode": "NULLABLE"}}},
		"rows":         []any{map[string]any{"f": []any{map[string]any{"v": "1"}}}},
		"totalRows":    "1",
	})
}

func (f *fakeBigQuery) seen() ([]string, []string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.authorizations...), append([]string(nil), f.projects...)
}

func queryOne(t *testing.T, db *sql.DB) int64 {
	t.Helper()
	var one int64
	err := db.QueryRowContext(context.Background(), "SELECT 1 AS one").Scan(&one)
	if err != nil {
		t.Fatalf("query: %v", err)
	}
	return one
}

// TestConnectorUsesItsExtraOptions: a pool opened from NewConnector sends its queries with the
// token source it was given, which a connection string has no way to name.
func TestConnectorUsesItsExtraOptions(t *testing.T) {
	fake := &fakeBigQuery{}
	server := httptest.NewServer(fake)
	defer server.Close()

	connector, err := NewConnector("bigquery://the-project/us-east4/the_dataset?endpoint="+server.URL,
		option.WithTokenSource(oauth2.StaticTokenSource(&oauth2.Token{AccessToken: "from-the-option", TokenType: "Bearer"})))
	if err != nil {
		t.Fatalf("NewConnector: %v", err)
	}
	db := sql.OpenDB(connector)
	defer db.Close()

	if got := queryOne(t, db); got != 1 {
		t.Fatalf("got %d, want 1", got)
	}
	authorizations, projects := fake.seen()
	if len(authorizations) == 0 {
		t.Fatal("the fake saw no request")
	}
	for _, a := range authorizations {
		if a != "Bearer from-the-option" {
			t.Fatalf("a request carried Authorization %q, want the option's token", a)
		}
	}
	for _, p := range projects {
		if p != "the-project" {
			t.Fatalf("a query ran in project %q, want the connection string's", p)
		}
	}
}

// TestConnectorWithoutExtraOptionsIsOpen: with no extra options a connector's client is the one
// Open builds from the same string. The control for the test above: here no token reaches the fake.
func TestConnectorWithoutExtraOptionsIsOpen(t *testing.T) {
	for name, open := range map[string]func(string) (*sql.DB, error){
		"Open": func(uri string) (*sql.DB, error) { return sql.Open("bigquery", uri) },
		"NewConnector": func(uri string) (*sql.DB, error) {
			connector, err := NewConnector(uri)
			if err != nil {
				return nil, err
			}
			return sql.OpenDB(connector), nil
		},
	} {
		t.Run(name, func(t *testing.T) {
			fake := &fakeBigQuery{}
			server := httptest.NewServer(fake)
			defer server.Close()

			db, err := open("bigquery://the-project/the_dataset?disable_auth=true&endpoint=" + server.URL)
			if err != nil {
				t.Fatalf("open: %v", err)
			}
			defer db.Close()

			if got := queryOne(t, db); got != 1 {
				t.Fatalf("got %d, want 1", got)
			}
			authorizations, _ := fake.seen()
			for _, a := range authorizations {
				if a != "" {
					t.Fatalf("a request carried Authorization %q, want none", a)
				}
			}
		})
	}
}

// TestNewConnectorRefusesABadString: the string is checked when the connector is made, not at the
// first query.
func TestNewConnectorRefusesABadString(t *testing.T) {
	for _, uri := range []string{"scanner", "mysql://x/y", "bigquery://p/a/b/c"} {
		_, err := NewConnector(uri)
		if err == nil {
			t.Fatalf("NewConnector(%q) succeeded", uri)
		}
	}
}

// TestConnectorOptionsComeAfterTheString: an extra option overrides the same option set by the
// string, because it is applied after it: here the endpoint.
func TestConnectorOptionsComeAfterTheString(t *testing.T) {
	fromString := &fakeBigQuery{}
	stringServer := httptest.NewServer(fromString)
	defer stringServer.Close()
	fromOption := &fakeBigQuery{}
	optionServer := httptest.NewServer(fromOption)
	defer optionServer.Close()

	connector, err := NewConnector("bigquery://the-project/the_dataset?disable_auth=true&endpoint="+stringServer.URL, option.WithEndpoint(optionServer.URL))
	if err != nil {
		t.Fatalf("NewConnector: %v", err)
	}
	db := sql.OpenDB(connector)
	defer db.Close()

	if got := queryOne(t, db); got != 1 {
		t.Fatalf("got %d, want 1", got)
	}
	if authorizations, _ := fromOption.seen(); len(authorizations) == 0 {
		t.Fatal("the query did not go to the option's endpoint")
	}
	if authorizations, _ := fromString.seen(); len(authorizations) != 0 {
		t.Fatalf("the string's endpoint saw %d requests; the option should have replaced it", len(authorizations))
	}
}
