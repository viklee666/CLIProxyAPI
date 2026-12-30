package management

import (
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/MoeForge/moego/json"
	"github.com/MoeForge/moego/ojson"
	"github.com/gin-gonic/gin"
	"github.com/router-for-me/CLIProxyAPI/v8/internal/registry"
	coreauth "github.com/router-for-me/CLIProxyAPI/v8/sdk/cliproxy/auth"
	coreexecutor "github.com/router-for-me/CLIProxyAPI/v8/sdk/cliproxy/executor"
)

func TestChatPlanCalendar(t *testing.T) {
	for _, tc := range []struct{ repeat, start, after, want string }{
		{"once", "2026-03-08", "2026-03-07T12:00:00Z", ""}, // DST gap
		{"daily", "2026-03-07", "2026-03-07T12:00:00Z", "2026-03-09T06:30:00Z"},
		{"weekly", "2026-03-07", "2026-03-07T12:00:00Z", "2026-03-09T06:30:00Z"},
		{"monthly", "2026-01-31", "2026-02-01T00:00:00Z", "2026-03-31T06:30:00Z"},
		{"yearly", "2024-02-29", "2026-02-01T00:00:00Z", "2028-02-29T07:30:00Z"},
		{"dates", "", "2026-01-01T07:30:00Z", "2026-02-01T07:30:00Z"},
	} {
		t.Run(tc.repeat, func(t *testing.T) {
			p := chatPlan{Start: tc.start, Zone: "America/New_York", Repeat: tc.repeat, Times: []string{"02:30"}, Dates: []string{"2026-02-01", "2026-01-01"}, Weekdays: []int{1, 3}, Model: "m", Prompt: "hi", AuthIDs: []string{"a"}}
			if err := p.validate(); err != nil {
				t.Fatal(err)
			}
			after, _ := time.Parse(time.RFC3339, tc.after)
			want, _ := time.Parse(time.RFC3339, tc.want)
			if got := p.next(after); !got.Equal(want) {
				t.Errorf("got %v, want %v", got, want)
			}
		})
	}
}

func TestChatSchedulePersistence(t *testing.T) {
	var s chatStore
	dir := t.TempDir()
	if err := s.load(dir); err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 4, 5, 0, 0, 0, 0, time.UTC)
	plan := chatPlan{Start: "2026-04-05", End: "2026-04-06", Zone: "Asia/Shanghai", Repeat: "daily", Times: []string{"10:00", "09:00", "09:00"}, Model: "m", Prompt: "hi", AuthIDs: []string{"a"}}
	if err := plan.validate(); err != nil {
		t.Fatal(err)
	}
	state, code, message := s.change(scheduleChange{Action: "save", Plan: plan}, now)
	if code != 200 {
		t.Fatal(message)
	}
	id := state.Tasks[0].ID
	if !state.Tasks[0].Next.Equal(now.Add(time.Hour)) {
		t.Fatal(state)
	}
	s.change(scheduleChange{Action: "pause", ID: id}, now)
	if _, ok := s.claim(now.Add(time.Hour)); ok {
		t.Fatal("paused task ran")
	}
	s.change(scheduleChange{Action: "resume", ID: id}, now.Add(time.Hour))
	if _, ok := s.claim(now.Add(time.Hour)); ok {
		t.Fatal("resume replayed past dispatch")
	}
	if _, ok := s.claim(now.Add(2 * time.Hour)); !ok {
		t.Fatal("missing due task")
	}
	var restart chatStore
	if err := restart.load(dir); err != nil {
		t.Fatal(err)
	}
	if _, ok := restart.claim(now.Add(2 * time.Hour)); ok {
		t.Fatal("duplicate after restart")
	}
	if task, ok := restart.claim(now.Add(26 * time.Hour)); !ok || !task.Next.IsZero() {
		t.Fatal("end date or catch-up not respected")
	}
}

func TestChatScheduleAPIAndPinnedBatch(t *testing.T) {
	m := coreauth.NewManager(nil, &coreauth.RoundRobinSelector{}, nil)
	exec := &pelicanTestExecutor{response: coreexecutor.Response{Payload: []byte(`{"choices":[{"message":{"content":"ok"}}]}`)}}
	m.RegisterExecutor(exec)
	h := &Handler{authManager: m}
	if err := h.chats.load(t.TempDir()); err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"schedule-a", "schedule-b", "schedule-api"} {
		kind := coreauth.AuthKindOAuth
		if id == "schedule-api" {
			kind = coreauth.AuthKindAPIKey
		}
		a := &coreauth.Auth{ID: id, FileName: id + ".json", Provider: exec.Identifier(), Status: coreauth.StatusActive, Attributes: map[string]string{coreauth.AttributeAuthKind: kind}, Metadata: map[string]any{"access_token": "not-saved"}}
		if _, err := m.Register(coreauth.WithSkipPersist(t.Context()), a); err != nil {
			t.Fatal(err)
		}
		registry.GetGlobalRegistry().RegisterClient(id, a.Provider, []*registry.ModelInfo{{ID: "chat-test"}})
		t.Cleanup(func() { registry.GetGlobalRegistry().UnregisterClient(id) })
	}
	r := gin.New()
	r.POST("/tasks", h.ChatSchedulesV8)
	post := func(change scheduleChange, want int) chatState {
		t.Helper()
		body, _ := json.Marshal(change)
		w := httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/tasks", strings.NewReader(string(body))))
		if w.Code != want {
			t.Fatalf("status %d: %s", w.Code, w.Body.String())
		}
		var state chatState
		if err := json.Unmarshal(w.Body.Bytes(), &state); err != nil {
			t.Fatal(err)
		}
		return state
	}
	post(scheduleChange{Action: "default", DefaultPrompt: "new default"}, 200)
	p := chatPlan{AuthIDs: []string{"schedule-a", "schedule-api"}, Prompt: "hello", Model: "chat-test", Zone: "UTC", Start: "2099-01-01", Repeat: "once", Times: []string{"14:21"}}
	post(scheduleChange{Action: "save", Plan: p}, 400)
	p.AuthIDs[1] = "schedule-b"
	state := post(scheduleChange{Action: "save", Plan: p}, 200)
	if state.DefaultPrompt != "new default" || len(state.Tasks) != 1 {
		t.Fatal(state)
	}
	task, ok := h.chats.claim(state.Tasks[0].Next)
	if !ok {
		t.Fatal("missing task")
	}
	h.runScheduledChat(t.Context(), task)
	if !slices.Equal(exec.calls, p.AuthIDs) || !exec.retryOff || ojson.GetBytes(exec.request.Payload, "messages.0.content").String() != "hello" || exec.request.Model != "chat-test" {
		t.Fatalf("incorrect dispatch: %v", exec.calls)
	}
	if _, ok := h.chats.claim(state.Tasks[0].Next.Add(time.Hour)); ok {
		t.Fatal("one-shot fired twice")
	}
	data, err := os.ReadFile(h.chats.path)
	if err != nil || strings.Contains(string(data), "not-saved") || ojson.GetBytes(data, "tasks.0.status").String() != "success" {
		t.Fatal("incorrect persisted state")
	}
	post(scheduleChange{Action: "delete", ID: task.ID}, 200)
}
