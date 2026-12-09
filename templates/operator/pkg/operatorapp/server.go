// Package operatorapp provides the reusable lightweight CPU-only control plane
// for VerdantFlare Operator Apps (<=30 MiB, 0 GPU, 0 K8s RBAC).
// Two core businesses:
//  1. Engine / Job / Pod status monitor (via Station Runtime Operator Engine API)
//  2. Unified Task List cards (UI + MCP invocations in one ledger with ACL & stop gate)
package operatorapp

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"
)

var (
	ErrUnauthenticated = errors.New("UNAUTHENTICATED")
	ErrForbidden       = errors.New("PERMISSION_DENIED")
	ErrAppStopped      = errors.New("APP_STOPPED")
	ErrNotFound        = errors.New("NOT_FOUND")
)

// Principal identifies the authenticated end-user and organization forwarded
// by Studio session proxy (UI) or MCP gateway (MCP).
type Principal struct {
	UserID         string
	OrganizationID string
	ProjectID      string
	CanManage      bool
}

// TaskRecord represents one task card in the operator's unified ledger.
type TaskRecord struct {
	TaskID           string         `json:"taskId"`
	AppID            string         `json:"appId"`
	Source           string         `json:"source"` // "ui" or "mcp"
	UserID           string         `json:"userId"`
	OrganizationID   string         `json:"organizationId"`
	ProjectID        string         `json:"projectId"`
	IdempotencyKey   string         `json:"idempotencyKey,omitempty"`
	Status           string         `json:"status"` // queued, running, succeeded, failed, cancelled
	InputArtifactID  string         `json:"inputArtifactId,omitempty"`
	OutputArtifactID string         `json:"outputArtifactId,omitempty"`
	Params           map[string]any `json:"params,omitempty"`
	ErrorCode        string         `json:"errorCode,omitempty"`
	ErrorMessage     string         `json:"errorMessage,omitempty"`
	CreatedAt        string         `json:"createdAt"`
	UpdatedAt        string         `json:"updatedAt"`
}

// TaskStore abstracts the operator's PostgreSQL schema ledger (app_<app_id>).
type TaskStore interface {
	CreateOrReplay(ctx context.Context, task TaskRecord) (TaskRecord, bool, error)
	ListByOrg(ctx context.Context, orgID, projectID string, limit int) ([]TaskRecord, error)
	GetByOrg(ctx context.Context, orgID, taskID string) (TaskRecord, error)
}

// RuntimeProxy forwards Engine monitor reads and controlled writes (warm/reclaim)
// to Station Runtime /internal/v1/operator-engine/{app_id}/* using the projected SA token.
type RuntimeProxy interface {
	Forward(ctx context.Context, method, subPath string, body []byte) (status int, respBody []byte, err error)
}

// Config configures an Operator App control-plane HTTP handler.
type Config struct {
	AppID        string
	Store        TaskStore
	Runtime      RuntimeProxy
	IsStopped    func(ctx context.Context) bool
	OnTaskQueued func(ctx context.Context, task TaskRecord)
	StaticFS     http.Handler // optional go:embed Vue UI handler
}

type Server struct {
	cfg Config
}

func NewServer(cfg Config) *Server {
	return &Server{cfg: cfg}
}

type createTaskRequest struct {
	Source          string         `json:"source"`
	IdempotencyKey  string         `json:"idempotencyKey"`
	InputArtifactID string         `json:"inputArtifactId"`
	Params          map[string]any `json:"params"`
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	// Liveness probe for AppCenter: strictly lightweight, NEVER wakes GPU.
	if r.Method == http.MethodGet && r.URL.Path == "/healthz" {
		writeJSON(w, http.StatusOK, map[string]any{"status": "ok", "appId": s.cfg.AppID})
		return
	}
	if strings.HasPrefix(r.URL.Path, "/api/v1/engine/") {
		s.handleEngine(w, r)
		return
	}
	if r.URL.Path == "/api/v1/tasks" || strings.HasPrefix(r.URL.Path, "/api/v1/tasks/") {
		s.handleTasks(w, r)
		return
	}
	if s.cfg.StaticFS != nil {
		s.cfg.StaticFS.ServeHTTP(w, r)
		return
	}
	writeErr(w, http.StatusNotFound, "NOT_FOUND", "route not found")
}

func extractPrincipal(r *http.Request) (Principal, error) {
	p := Principal{
		UserID:         strings.TrimSpace(r.Header.Get("X-User-Id")),
		OrganizationID: strings.TrimSpace(r.Header.Get("X-Organization-Id")),
		ProjectID:      strings.TrimSpace(r.Header.Get("X-Project-Id")),
		CanManage:      strings.EqualFold(strings.TrimSpace(r.Header.Get("X-App-Manage")), "true"),
	}
	if p.UserID == "" || p.OrganizationID == "" {
		return Principal{}, ErrUnauthenticated
	}
	return p, nil
}

func (s *Server) handleEngine(w http.ResponseWriter, r *http.Request) {
	p, err := extractPrincipal(r)
	if err != nil {
		writeErr(w, http.StatusUnauthorized, "UNAUTHENTICATED", "missing user identity headers")
		return
	}
	sub := strings.TrimPrefix(r.URL.Path, "/api/v1/engine/")
	isWrite := r.Method != http.MethodGet
	if isWrite && !p.CanManage {
		writeErr(w, http.StatusForbidden, "PERMISSION_DENIED", "app:manage permission required for engine operations")
		return
	}
	if s.cfg.Runtime == nil {
		writeErr(w, http.StatusServiceUnavailable, "RUNTIME_UNAVAILABLE", "runtime operator engine proxy not configured")
		return
	}
	var body []byte
	if r.Body != nil {
		body, _ = io.ReadAll(io.LimitReader(r.Body, 64<<10))
	}
	status, resp, err := s.cfg.Runtime.Forward(r.Context(), r.Method, sub, body)
	if err != nil {
		writeErr(w, http.StatusBadGateway, "RUNTIME_UNAVAILABLE", "failed to reach station runtime")
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_, _ = w.Write(resp)
}

func (s *Server) handleTasks(w http.ResponseWriter, r *http.Request) {
	p, err := extractPrincipal(r)
	if err != nil {
		writeErr(w, http.StatusUnauthorized, "UNAUTHENTICATED", "missing user identity headers")
		return
	}
	if s.cfg.Store == nil {
		writeErr(w, http.StatusServiceUnavailable, "STORE_UNAVAILABLE", "task ledger store not configured")
		return
	}

	if r.URL.Path == "/api/v1/tasks" && r.Method == http.MethodGet {
		items, err := s.cfg.Store.ListByOrg(r.Context(), p.OrganizationID, p.ProjectID, 50)
		if err != nil {
			writeErr(w, http.StatusInternalServerError, "INTERNAL", "failed to list tasks")
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"items": items})
		return
	}

	if r.URL.Path == "/api/v1/tasks" && r.Method == http.MethodPost {
		// Stop gate: reject new tasks when app desired_state is stopped.
		if s.cfg.IsStopped != nil && s.cfg.IsStopped(r.Context()) {
			writeErr(w, http.StatusConflict, "APP_STOPPED", "application is stopped")
			return
		}
		var req createTaskRequest
		dec := json.NewDecoder(io.LimitReader(r.Body, 64<<10))
		dec.DisallowUnknownFields()
		if err := dec.Decode(&req); err != nil {
			writeErr(w, http.StatusBadRequest, "INVALID_ARGUMENT", "invalid task payload")
			return
		}
		source := req.Source
		if source != "mcp" {
			source = "ui"
		}
		now := time.Now().UTC().Format(time.RFC3339)
		rec := TaskRecord{
			AppID:           s.cfg.AppID,
			Source:          source,
			UserID:          p.UserID,
			OrganizationID:  p.OrganizationID,
			ProjectID:       p.ProjectID,
			IdempotencyKey:  strings.TrimSpace(req.IdempotencyKey),
			Status:          "queued",
			InputArtifactID: strings.TrimSpace(req.InputArtifactID),
			Params:          req.Params,
			CreatedAt:       now,
			UpdatedAt:       now,
		}
		saved, replayed, err := s.cfg.Store.CreateOrReplay(r.Context(), rec)
		if err != nil {
			writeErr(w, http.StatusConflict, "TASK_CONFLICT", err.Error())
			return
		}
		if !replayed && s.cfg.OnTaskQueued != nil {
			go s.cfg.OnTaskQueued(context.Background(), saved)
		}
		status := http.StatusCreated
		if replayed {
			status = http.StatusOK
		}
		writeJSON(w, status, saved)
		return
	}

	if strings.HasPrefix(r.URL.Path, "/api/v1/tasks/") && r.Method == http.MethodGet {
		taskID := strings.TrimPrefix(r.URL.Path, "/api/v1/tasks/")
		rec, err := s.cfg.Store.GetByOrg(r.Context(), p.OrganizationID, taskID)
		if errors.Is(err, ErrNotFound) {
			writeErr(w, http.StatusNotFound, "NOT_FOUND", "task not found")
			return
		}
		if err != nil {
			writeErr(w, http.StatusInternalServerError, "INTERNAL", "failed to load task")
			return
		}
		writeJSON(w, http.StatusOK, rec)
		return
	}

	writeErr(w, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "method not allowed")
}

// MemoryTaskStore is an in-memory TaskStore for tests and local prototyping.
type MemoryTaskStore struct {
	mu    sync.Mutex
	seq   int
	tasks []TaskRecord
}

func (m *MemoryTaskStore) CreateOrReplay(_ context.Context, task TaskRecord) (TaskRecord, bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if task.IdempotencyKey != "" {
		for _, existing := range m.tasks {
			if existing.OrganizationID == task.OrganizationID && existing.IdempotencyKey == task.IdempotencyKey {
				return existing, true, nil
			}
		}
	}
	m.seq++
	task.TaskID = task.AppID + "-task-" + string(rune('0'+m.seq%10))
	if m.seq >= 10 {
		task.TaskID = task.AppID + "-task-" + time.Now().UTC().Format("150405.000")
	}
	m.tasks = append(m.tasks, task)
	return task, false, nil
}

func (m *MemoryTaskStore) ListByOrg(_ context.Context, orgID, projectID string, limit int) ([]TaskRecord, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]TaskRecord, 0)
	for i := len(m.tasks) - 1; i >= 0; i-- {
		t := m.tasks[i]
		if t.OrganizationID != orgID {
			continue
		}
		if projectID != "" && t.ProjectID != projectID {
			continue
		}
		out = append(out, t)
		if limit > 0 && len(out) >= limit {
			break
		}
	}
	return out, nil
}

func (m *MemoryTaskStore) GetByOrg(_ context.Context, orgID, taskID string) (TaskRecord, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, t := range m.tasks {
		if t.OrganizationID == orgID && t.TaskID == taskID {
			return t, nil
		}
	}
	return TaskRecord{}, ErrNotFound
}

// HTTPRuntimeProxy forwards requests to Station Runtime Operator Engine API.
type HTTPRuntimeProxy struct {
	BaseURL     string
	AppID       string
	TokenReader func() (string, error)
	Client      *http.Client
}

func (p *HTTPRuntimeProxy) Forward(ctx context.Context, method, subPath string, body []byte) (int, []byte, error) {
	token, err := p.TokenReader()
	if err != nil {
		return 0, nil, err
	}
	client := p.Client
	if client == nil {
		client = &http.Client{Timeout: 15 * time.Second}
	}
	url := strings.TrimRight(p.BaseURL, "/") + "/internal/v1/operator-engine/" + p.AppID + "/" + strings.TrimLeft(subPath, "/")
	req, err := http.NewRequestWithContext(ctx, method, url, bytes.NewReader(body))
	if err != nil {
		return 0, nil, err
	}
	req.Header.Set("Authorization", "Bearer "+strings.TrimSpace(token))
	if len(body) > 0 {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := client.Do(req)
	if err != nil {
		return 0, nil, err
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	return resp.StatusCode, data, err
}

func writeErr(w http.ResponseWriter, status int, code, msg string) {
	writeJSON(w, status, map[string]any{"errorCode": code, "message": msg})
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}
