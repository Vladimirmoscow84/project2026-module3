package main

import (
	"bytes"
	"context"
	"database/sql"
	"database/sql/driver"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

type scriptedDB struct {
	mu       sync.Mutex
	queryErr error
	rows     driver.Rows
	queries  []scriptedQueryCall
	execs    int
}

type scriptedQueryCall struct {
	query string
	args  []driver.NamedValue
}

type scriptedDriver struct{ db *scriptedDB }
type scriptedConn struct{ db *scriptedDB }

type scriptedRows struct {
	columns []string
	values  []driver.Value
	done    bool
}

var scriptedDriverID atomic.Uint64

func (d scriptedDriver) Open(string) (driver.Conn, error) { return scriptedConn{db: d.db}, nil }
func (scriptedConn) Prepare(string) (driver.Stmt, error) {
	return nil, fmt.Errorf("prepare is not supported")
}
func (scriptedConn) Close() error { return nil }
func (scriptedConn) Begin() (driver.Tx, error) {
	return nil, fmt.Errorf("transactions are not supported")
}

func (c scriptedConn) QueryContext(_ context.Context, query string, args []driver.NamedValue) (driver.Rows, error) {
	c.db.mu.Lock()
	defer c.db.mu.Unlock()
	c.db.queries = append(c.db.queries, scriptedQueryCall{query: query, args: append([]driver.NamedValue(nil), args...)})
	return c.db.rows, c.db.queryErr
}

func (c scriptedConn) ExecContext(context.Context, string, []driver.NamedValue) (driver.Result, error) {
	c.db.mu.Lock()
	defer c.db.mu.Unlock()
	c.db.execs++
	return driver.RowsAffected(1), nil
}

func (scriptedConn) CheckNamedValue(*driver.NamedValue) error { return nil }

func (r *scriptedRows) Columns() []string { return r.columns }
func (*scriptedRows) Close() error        { return nil }
func (r *scriptedRows) Next(dest []driver.Value) error {
	if r.done {
		return io.EOF
	}
	r.done = true
	copy(dest, r.values)
	return nil
}

func openScriptedDB(t *testing.T, db *scriptedDB) *sql.DB {
	t.Helper()
	name := fmt.Sprintf("edu-backend-regression-%d", scriptedDriverID.Add(1))
	sql.Register(name, scriptedDriver{db: db})
	conn, err := sql.Open(name, "")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	return conn
}

func TestCalculateScoreUsesInjectedSeam(t *testing.T) {
	calls := 0
	app := &App{Score: func(resume, vacancy string) int {
		calls++
		if resume != "resume" || vacancy != "vacancy" {
			t.Fatalf("unexpected scorer input: %q / %q", resume, vacancy)
		}
		return 42
	}}
	if got := app.calculateScore("resume", "vacancy"); got != 42 {
		t.Fatalf("score=%d, want 42", got)
	}
	if calls != 1 {
		t.Fatalf("scorer calls=%d, want 1", calls)
	}
}

func TestCalculateScoreRequiresWiring(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Fatal("missing score dependency was accepted")
		}
	}()
	(&App{}).calculateScore("resume", "vacancy")
}

func TestScoreOnlyInputRejectsWhitespaceResume(t *testing.T) {
	if _, err := validateAnalysisInput([]byte(" \n\t\u00a0 "), "Go"); err == nil {
		t.Fatal("whitespace-only resume accepted")
	}
}

func TestScoreOnlyGetUsesSessionOwnerAndStoredSource(t *testing.T) {
	score := 0
	result, err := json.Marshal(Result{Score: &score})
	if err != nil {
		t.Fatal(err)
	}
	dbState := &scriptedDB{rows: &scriptedRows{
		columns: []string{"analysis_id", "vacancy_text", "created_at", "score_source", "result"},
		values:  []driver.Value{"41", "Go", time.Unix(0, 0).UTC(), "random-v1", result},
	}}
	db := openScriptedDB(t, dbState)
	sessions := NewSessions()
	token, err := sessions.Create("7", time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	scoreCalls := 0
	a := &App{DB: db, Sessions: sessions, Score: func(string, string) int {
		scoreCalls++
		return 17
	}}
	req := httptest.NewRequest(http.MethodGet, "/api/v1/analyses/41", nil)
	req.AddCookie(sessionCookie(token, false))
	rec := httptest.NewRecorder()
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/v1/analyses/{analysis_id}", a.handleGetAnalysis)
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	var got Analysis
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if got.AnalysisID != "41" || got.ScoreSource != "random-v1" || got.Result.Score == nil || *got.Result.Score != 0 {
		t.Fatalf("stored analysis was not returned: %#v", got)
	}
	if scoreCalls != 0 {
		t.Fatalf("GET recomputed score: calls=%d", scoreCalls)
	}
	dbState.mu.Lock()
	defer dbState.mu.Unlock()
	if len(dbState.queries) != 1 || len(dbState.queries[0].args) != 2 || dbState.queries[0].args[1].Value != "7" {
		t.Fatalf("query did not constrain the session owner: %#v", dbState.queries)
	}
	if strings.Contains(dbState.queries[0].query, "resume_text") {
		t.Fatal("GET should read stored result, not recompute from source texts")
	}
}

func TestScoreOnlyGetMapsWrappedNoRowsToNotFound(t *testing.T) {
	dbState := &scriptedDB{queryErr: fmt.Errorf("lookup failed: %w", sql.ErrNoRows)}
	db := openScriptedDB(t, dbState)
	sessions := NewSessions()
	token, err := sessions.Create("7", time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	a := &App{DB: db, Sessions: sessions}
	req := httptest.NewRequest(http.MethodGet, "/api/v1/analyses/41", nil)
	req.AddCookie(sessionCookie(token, false))
	rec := httptest.NewRecorder()
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/v1/analyses/{analysis_id}", a.handleGetAnalysis)
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("wrapped sql.ErrNoRows status=%d body=%s", rec.Code, rec.Body.String())
	}
}

func multipartWriter(t *testing.T, body *bytes.Buffer) *multipart.Writer {
	t.Helper()
	form := multipart.NewWriter(body)
	part, err := form.CreateFormFile("resume_file", "resume.txt")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := part.Write([]byte("Go")); err != nil {
		t.Fatal(err)
	}
	if err := form.WriteField("vacancy_text", "Go"); err != nil {
		t.Fatal(err)
	}
	return form
}

var _ driver.QueryerContext = scriptedConn{}
var _ driver.ExecerContext = scriptedConn{}
