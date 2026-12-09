package operatorapp

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

type stubRuntime struct {
	calls int
}

func (r *stubRuntime) Forward(_ context.Context, method, subPath string, _ []byte) (int, []byte, error) {
	r.calls++
	return http.StatusOK, []byte(`{"ok":true,"sub":"` + subPath + `","method":"` + method + `"}`), nil
}

func TestOperatorTemplateUnifiedTasksACLStopGateAndHealthz(t *testing.T) {
	store := &MemoryTaskStore{}
	rt := &stubRuntime{}
	stopped := false
	srv := NewServer(Config{
		AppID:     "image-sr",
		Store:     store,
		Runtime:   rt,
		IsStopped: func(context.Context) bool { return stopped },
	})

	// 1. /healthz returns 200 without auth and without calling Runtime / waking GPU.
	w := httptest.NewRecorder()
	srv.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/healthz", nil))
	if w.Code != http.StatusOK || rt.calls != 0 {
		t.Fatalf("healthz failed or called runtime: code=%d calls=%d", w.Code, rt.calls)
	}

	// 2. Submit UI task & MCP task under org-1 -> both appear in unified list with correct source.
	reqUI := httptest.NewRequest(http.MethodPost, "/api/v1/tasks", bytes.NewBufferString(`{"source":"ui","idempotencyKey":"k1","inputArtifactId":"art-1"}`))
	reqUI.Header.Set("X-User-Id", "u1")
	reqUI.Header.Set("X-Organization-Id", "org-1")
	reqUI.Header.Set("X-Project-Id", "prj-1")
	wUI := httptest.NewRecorder()
	srv.ServeHTTP(wUI, reqUI)
	if wUI.Code != http.StatusCreated {
		t.Fatalf("ui task failed: %d %s", wUI.Code, wUI.Body.String())
	}

	// Replay same idempotencyKey -> 200 idempotent replay.
	reqReplay := httptest.NewRequest(http.MethodPost, "/api/v1/tasks", bytes.NewBufferString(`{"source":"ui","idempotencyKey":"k1","inputArtifactId":"art-1"}`))
	reqReplay.Header.Set("X-User-Id", "u1")
	reqReplay.Header.Set("X-Organization-Id", "org-1")
	reqReplay.Header.Set("X-Project-Id", "prj-1")
	wReplay := httptest.NewRecorder()
	srv.ServeHTTP(wReplay, reqReplay)
	if wReplay.Code != http.StatusOK {
		t.Fatalf("expected 200 replay, got %d", wReplay.Code)
	}

	reqMCP := httptest.NewRequest(http.MethodPost, "/api/v1/tasks", bytes.NewBufferString(`{"source":"mcp","idempotencyKey":"k2","inputArtifactId":"art-2"}`))
	reqMCP.Header.Set("X-User-Id", "u1")
	reqMCP.Header.Set("X-Organization-Id", "org-1")
	reqMCP.Header.Set("X-Project-Id", "prj-1")
	wMCP := httptest.NewRecorder()
	srv.ServeHTTP(wMCP, reqMCP)
	if wMCP.Code != http.StatusCreated {
		t.Fatalf("mcp task failed: %d", wMCP.Code)
	}

	// List as org-1 sees 2 tasks; list as org-2 sees 0 tasks (strict org ACL).
	reqList1 := httptest.NewRequest(http.MethodGet, "/api/v1/tasks", nil)
	reqList1.Header.Set("X-User-Id", "u1")
	reqList1.Header.Set("X-Organization-Id", "org-1")
	wList1 := httptest.NewRecorder()
	srv.ServeHTTP(wList1, reqList1)
	var listResp struct{ Items []TaskRecord }
	if err := json.Unmarshal(wList1.Body.Bytes(), &listResp); err != nil || len(listResp.Items) != 2 {
		t.Fatalf("expected 2 unified tasks for org-1, got %s", wList1.Body.String())
	}

	reqList2 := httptest.NewRequest(http.MethodGet, "/api/v1/tasks", nil)
	reqList2.Header.Set("X-User-Id", "u2")
	reqList2.Header.Set("X-Organization-Id", "org-2")
	wList2 := httptest.NewRecorder()
	srv.ServeHTTP(wList2, reqList2)
	var listResp2 struct{ Items []TaskRecord }
	if err := json.Unmarshal(wList2.Body.Bytes(), &listResp2); err != nil || len(listResp2.Items) != 0 {
		t.Fatalf("org-2 must not see org-1 tasks: %s", wList2.Body.String())
	}

	// 3. Engine write requires app:manage permission.
	reqWarmNoPerm := httptest.NewRequest(http.MethodPost, "/api/v1/engine/warm", bytes.NewBufferString(`{"leaseId":"l1"}`))
	reqWarmNoPerm.Header.Set("X-User-Id", "u1")
	reqWarmNoPerm.Header.Set("X-Organization-Id", "org-1")
	wWarmNoPerm := httptest.NewRecorder()
	srv.ServeHTTP(wWarmNoPerm, reqWarmNoPerm)
	if wWarmNoPerm.Code != http.StatusForbidden {
		t.Fatalf("expected 403 without app:manage, got %d", wWarmNoPerm.Code)
	}

	// 4. Stop gate blocks new tasks with 409 APP_STOPPED.
	stopped = true
	reqStopped := httptest.NewRequest(http.MethodPost, "/api/v1/tasks", bytes.NewBufferString(`{"source":"ui","idempotencyKey":"k3"}`))
	reqStopped.Header.Set("X-User-Id", "u1")
	reqStopped.Header.Set("X-Organization-Id", "org-1")
	wStopped := httptest.NewRecorder()
	srv.ServeHTTP(wStopped, reqStopped)
	if wStopped.Code != http.StatusConflict || !strings.Contains(wStopped.Body.String(), "APP_STOPPED") {
		t.Fatalf("expected 409 APP_STOPPED, got %d %s", wStopped.Code, wStopped.Body.String())
	}
}
