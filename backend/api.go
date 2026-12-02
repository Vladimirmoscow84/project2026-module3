package main

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	mathrand "math/rand/v2"
	"mime/multipart"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

const (
	loginBodyLimit   = 8 << 10
	multipartLimit   = 512 << 10
	resumeLimit      = 128 << 10
	vacancyRuneLimit = 20000
)

type User struct {
	UserID string `json:"user_id"`
	Email  string `json:"email"`
}

type Result struct {
	Score *int `json:"score"`
}

type Analysis struct {
	AnalysisID  string    `json:"analysis_id"`
	Vacancy     string    `json:"vacancy_text"`
	CreatedAt   time.Time `json:"created_at"`
	ScoreSource string    `json:"score_source"`
	Result      Result    `json:"result"`
}

type loginRequest struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

type analysisInput struct {
	ResumeText  string
	VacancyText string
}

func decodeJSON(r *http.Request, target any) error {
	body, err := io.ReadAll(io.LimitReader(r.Body, loginBodyLimit+1))
	if err != nil || len(body) > loginBodyLimit {
		return errors.New("request body is too large or unreadable")
	}
	decoder := json.NewDecoder(bytes.NewReader(body))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		return err
	}
	var extra any
	if err := decoder.Decode(&extra); err != io.EOF {
		return errors.New("request contains more than one JSON value")
	}
	return nil
}

func (a *App) handleHealth(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), time.Second)
	defer cancel()
	if err := a.DB.PingContext(ctx); err != nil {
		writeError(w, http.StatusServiceUnavailable, "not_ready", "Database unavailable")
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (a *App) userFromRequest(r *http.Request) (string, bool) {
	cookie, err := r.Cookie("edu_session")
	if err != nil || cookie.Value == "" {
		return "", false
	}
	return a.Sessions.Lookup(cookie.Value)
}

func (a *App) handleLogin(w http.ResponseWriter, r *http.Request) {
	if r.Header.Get("Content-Type") != "application/json" {
		writeError(w, http.StatusUnsupportedMediaType, "unsupported_media_type", "Expected application/json")
		return
	}
	var input loginRequest
	if err := decodeJSON(r, &input); err != nil || !strings.Contains(input.Email, "@") || input.Password == "" || len(input.Password) > 72 {
		writeError(w, http.StatusBadRequest, "invalid_input", "Email and password are required")
		return
	}
	email := strings.TrimSpace(input.Email)
	var id, hash string
	err := a.DB.QueryRowContext(r.Context(), `SELECT user_id::text, password_hash FROM users WHERE email=$1`, email).Scan(&id, &hash)
	if errors.Is(err, sql.ErrNoRows) || (err == nil && !CheckPassword(hash, input.Password)) {
		writeError(w, http.StatusUnauthorized, "invalid_login", "Invalid login")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "login_failed", "Login could not be completed")
		return
	}
	if previous, err := r.Cookie("edu_session"); err == nil && previous.Value != "" {
		a.Sessions.Delete(previous.Value)
	}
	token, err := a.Sessions.Create(id, time.Hour)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "session_failed", "Session creation failed")
		return
	}
	http.SetCookie(w, sessionCookie(token, false))
	writeJSON(w, http.StatusOK, User{UserID: id, Email: email})
}

func (a *App) handleMe(w http.ResponseWriter, r *http.Request) {
	id, ok := a.userFromRequest(r)
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthorized", "Valid session required")
		return
	}
	var email string
	if err := a.DB.QueryRowContext(r.Context(), `SELECT email FROM users WHERE user_id=$1`, id).Scan(&email); err != nil {
		writeError(w, http.StatusInternalServerError, "user_lookup_failed", "User lookup failed")
		return
	}
	writeJSON(w, http.StatusOK, User{UserID: id, Email: email})
}

func (a *App) handleLogout(w http.ResponseWriter, r *http.Request) {
	cookie, err := r.Cookie("edu_session")
	if err != nil || cookie.Value == "" {
		writeError(w, http.StatusUnauthorized, "unauthorized", "Valid session required")
		return
	}
	if _, ok := a.Sessions.Lookup(cookie.Value); !ok {
		writeError(w, http.StatusUnauthorized, "unauthorized", "Valid session required")
		return
	}
	a.Sessions.Delete(cookie.Value)
	http.SetCookie(w, sessionCookie("", true))
	w.WriteHeader(http.StatusNoContent)
}

func validateAnalysisInput(resume []byte, vacancy string) (analysisInput, error) {
	if len(resume) == 0 || len(resume) > resumeLimit || !utf8.Valid(resume) || strings.TrimSpace(string(resume)) == "" || bytesContainNUL(resume) {
		return analysisInput{}, errors.New("resume_file must be nonempty UTF-8 text without NUL and at most 131072 bytes")
	}
	if !utf8.ValidString(vacancy) || strings.TrimSpace(vacancy) == "" || utf8.RuneCountInString(vacancy) > vacancyRuneLimit {
		return analysisInput{}, errors.New("vacancy_text must contain 1–20000 UTF-8 characters")
	}
	return analysisInput{ResumeText: string(resume), VacancyText: vacancy}, nil
}

func bytesContainNUL(value []byte) bool {
	return bytes.IndexByte(value, 0) >= 0
}

func readResume(file multipart.File, size int64) ([]byte, error) {
	if size <= 0 || size > resumeLimit {
		return nil, errors.New("resume file size invalid")
	}
	value, err := io.ReadAll(io.LimitReader(file, resumeLimit+1))
	if err != nil || len(value) > resumeLimit {
		return nil, errors.New("resume file too large")
	}
	return value, nil
}

func scoreResume(resume, vacancy string) int {
	_ = resume
	_ = vacancy
	return mathrand.IntN(101)
}

func validateStoredScoreOnly(payload []byte, result Result) error {
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(payload, &fields); err != nil || fields == nil {
		return errors.New("stored result must be a JSON object")
	}
	for name := range fields {
		if name != "score" {
			return fmt.Errorf("stored result contains unknown field %q", name)
		}
	}
	if result.Score == nil || *result.Score < 0 || *result.Score > 100 {
		return errors.New("stored score is required and must be between 0 and 100")
	}
	return nil
}

func (a *App) handleCreateAnalysis(w http.ResponseWriter, r *http.Request) {
	userID, ok := a.userFromRequest(r)
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthorized", "Valid session required")
		return
	}
	if !strings.HasPrefix(r.Header.Get("Content-Type"), "multipart/form-data;") {
		writeError(w, http.StatusUnsupportedMediaType, "unsupported_media_type", "Expected multipart/form-data")
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, multipartLimit+1)
	if err := r.ParseMultipartForm(multipartLimit); err != nil {
		var maxErr *http.MaxBytesError
		if errors.As(err, &maxErr) {
			writeError(w, http.StatusRequestEntityTooLarge, "payload_too_large", "Request body too large")
		} else {
			writeError(w, http.StatusBadRequest, "invalid_input", "Malformed multipart body")
		}
		return
	}
	defer r.MultipartForm.RemoveAll()
	if len(r.MultipartForm.Value) != 1 || len(r.MultipartForm.File) != 1 || len(r.MultipartForm.Value["vacancy_text"]) != 1 || len(r.MultipartForm.File["resume_file"]) != 1 {
		writeError(w, http.StatusBadRequest, "invalid_input", "Expected exactly one resume_file and one vacancy_text")
		return
	}
	for key := range r.MultipartForm.Value {
		if key != "vacancy_text" {
			writeError(w, http.StatusBadRequest, "invalid_input", "Unexpected form field")
			return
		}
	}
	for key := range r.MultipartForm.File {
		if key != "resume_file" {
			writeError(w, http.StatusBadRequest, "invalid_input", "Unexpected file field")
			return
		}
	}
	header := r.MultipartForm.File["resume_file"][0]
	file, err := header.Open()
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_input", "resume_file is required")
		return
	}
	defer file.Close()
	if !strings.HasSuffix(strings.ToLower(header.Filename), ".txt") {
		writeError(w, http.StatusUnsupportedMediaType, "unsupported_file", "resume_file must be .txt")
		return
	}
	resume, err := readResume(file, header.Size)
	if err != nil {
		writeError(w, http.StatusRequestEntityTooLarge, "invalid_file", err.Error())
		return
	}
	input, err := validateAnalysisInput(resume, r.MultipartForm.Value["vacancy_text"][0])
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_input", err.Error())
		return
	}
	score := a.calculateScore(input.ResumeText, input.VacancyText)
	result := Result{Score: &score}
	resultJSON, err := json.Marshal(result)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "analysis_failed", "Analysis could not be prepared")
		return
	}
	const source = "random-v1"
	var id string
	var created time.Time
	err = a.DB.QueryRowContext(r.Context(), `INSERT INTO analyses(user_id,resume_text,vacancy_text,result,score_source)
		VALUES($1,$2,$3,$4,$5) RETURNING analysis_id::text, created_at`, userID, input.ResumeText, input.VacancyText, resultJSON, source).Scan(&id, &created)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "analysis_store_failed", "Analysis could not be stored")
		return
	}
	writeJSON(w, http.StatusCreated, Analysis{AnalysisID: id, Vacancy: input.VacancyText, CreatedAt: created, ScoreSource: source, Result: result})
}

func (a *App) handleListAnalyses(w http.ResponseWriter, r *http.Request) {
	userID, ok := a.userFromRequest(r)
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthorized", "Valid session required")
		return
	}
	rows, err := a.DB.QueryContext(r.Context(), `SELECT analysis_id::text,vacancy_text,created_at,score_source,result FROM analyses WHERE user_id=$1 ORDER BY created_at DESC,analysis_id DESC`, userID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "analysis_list_failed", "Analyses could not be loaded")
		return
	}
	defer rows.Close()
	items := []Analysis{}
	for rows.Next() {
		var item Analysis
		var resultJSON []byte
		if err := rows.Scan(&item.AnalysisID, &item.Vacancy, &item.CreatedAt, &item.ScoreSource, &resultJSON); err != nil || json.Unmarshal(resultJSON, &item.Result) != nil || validateStoredScoreOnly(resultJSON, item.Result) != nil {
			writeError(w, http.StatusInternalServerError, "analysis_list_failed", "Analyses could not be loaded")
			return
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		writeError(w, http.StatusInternalServerError, "analysis_list_failed", "Analyses could not be loaded")
		return
	}
	if err := rows.Close(); err != nil {
		writeError(w, http.StatusInternalServerError, "analysis_list_failed", "Analyses could not be loaded")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (a *App) handleGetAnalysis(w http.ResponseWriter, r *http.Request) {
	userID, ok := a.userFromRequest(r)
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthorized", "Valid session required")
		return
	}
	id := r.PathValue("analysis_id")
	unescaped, err := url.PathUnescape(id)
	if err != nil || unescaped == "" || unescaped[0] == '0' || strings.Trim(unescaped, "0123456789") != "" {
		writeError(w, http.StatusBadRequest, "invalid_id", "Invalid analysis id")
		return
	}
	if _, err := strconv.ParseInt(unescaped, 10, 64); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_id", "Invalid analysis id")
		return
	}
	var item Analysis
	var resultJSON []byte
	err = a.DB.QueryRowContext(r.Context(), `SELECT analysis_id::text,vacancy_text,created_at,score_source,result FROM analyses WHERE analysis_id=$1 AND user_id=$2`, unescaped, userID).Scan(&item.AnalysisID, &item.Vacancy, &item.CreatedAt, &item.ScoreSource, &resultJSON)
	if errors.Is(err, sql.ErrNoRows) {
		writeError(w, http.StatusNotFound, "not_found", "Analysis not found")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "analysis_lookup_failed", "Analysis could not be loaded")
		return
	}
	if err := json.Unmarshal(resultJSON, &item.Result); err != nil || validateStoredScoreOnly(resultJSON, item.Result) != nil {
		writeError(w, http.StatusInternalServerError, "analysis_lookup_failed", "Analysis result is invalid")
		return
	}
	writeJSON(w, http.StatusOK, item)
}
