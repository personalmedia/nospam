package history

import (
	"database/sql"
	"maps"
	"path/filepath"
	"testing"
	"time"
)

func newStore(t *testing.T) *Store {
	t.Helper()
	s, err := NewStore(filepath.Join(t.TempDir(), "nested", "history.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	return s
}

func addRecord(t *testing.T, s *Store, brokerID string, status Status, sentAt time.Time) *Record {
	t.Helper()
	r := &Record{
		BrokerID: brokerID, BrokerName: "Broker " + brokerID, Email: brokerID + "@example.com",
		Template: "gdpr", Status: status, SentAt: sentAt,
	}
	if err := s.Add(r); err != nil {
		t.Fatal(err)
	}
	return r
}

func addResponse(t *testing.T, s *Store, r BrokerResponse) int64 {
	t.Helper()
	if err := s.AddBrokerResponse(&r); err != nil {
		t.Fatal(err)
	}
	return r.ID
}

func addTask(t *testing.T, s *Store, brokerID string, taskType TaskType) int64 {
	t.Helper()
	task := &PendingTask{BrokerID: brokerID, BrokerName: "Broker " + brokerID, TaskType: taskType}
	if err := s.AddPendingTask(task); err != nil {
		t.Fatal(err)
	}
	return task.ID
}

func TestAddAndGetLastRequest(t *testing.T) {
	s := newStore(t)
	now := time.Now()

	if r, err := s.GetLastRequestForBroker("acme"); err != nil || r != nil {
		t.Fatalf("empty store: got %v, %v; want nil, nil", r, err)
	}

	latest := &Record{
		BrokerID: "acme", BrokerName: "Acme", Email: "privacy@acme.example", Template: "ccpa",
		Status: StatusFailed, MessageID: "msg-1", Error: "bounced", SentAt: now,
	}
	if err := s.Add(latest); err != nil {
		t.Fatal(err)
	}
	// Inserted afterwards but sent earlier: sent_at decides, not the id.
	addRecord(t, s, "acme", StatusSent, now.Add(-48*time.Hour))
	addRecord(t, s, "other", StatusSent, now.Add(time.Hour))

	got, err := s.GetLastRequestForBroker("acme")
	if err != nil {
		t.Fatal(err)
	}
	if got.ID != latest.ID || got.BrokerName != "Acme" || got.Email != latest.Email ||
		got.Template != "ccpa" || got.Status != StatusFailed || got.MessageID != "msg-1" || got.Error != "bounced" {
		t.Errorf("got %+v, want %+v", got, latest)
	}
	if !got.SentAt.Equal(now) {
		t.Errorf("sent at %v, want %v", got.SentAt, now)
	}
	if got.CreatedAt.IsZero() {
		t.Error("created_at not set")
	}
}

func TestGetRecentRequests(t *testing.T) {
	s := newStore(t)
	now := time.Now()
	addRecord(t, s, "old", StatusSent, now.Add(-2*time.Hour))
	addRecord(t, s, "new", StatusSent, now)
	addRecord(t, s, "mid", StatusSent, now.Add(-time.Hour))

	records, err := s.GetRecentRequests(2)
	if err != nil {
		t.Fatal(err)
	}
	if len(records) != 2 || records[0].BrokerID != "new" || records[1].BrokerID != "mid" {
		t.Errorf("got %+v, want new then mid", records)
	}
}

func TestStatsAndDeleteByStatus(t *testing.T) {
	s := newStore(t)
	check := func(wantTotal, wantSent, wantFailed int) {
		t.Helper()
		total, sent, failed, err := s.GetStats()
		if err != nil {
			t.Fatal(err)
		}
		if total != wantTotal || sent != wantSent || failed != wantFailed {
			t.Errorf("stats = %d/%d/%d, want %d/%d/%d", total, sent, failed, wantTotal, wantSent, wantFailed)
		}
	}
	check(0, 0, 0)

	now := time.Now()
	addRecord(t, s, "a", StatusSent, now)
	addRecord(t, s, "b", StatusSent, now)
	addRecord(t, s, "c", StatusFailed, now)
	addRecord(t, s, "d", StatusPending, now)
	check(4, 2, 1)

	n, err := s.DeleteByStatus(StatusFailed)
	if err != nil || n != 1 {
		t.Fatalf("DeleteByStatus = %d, %v; want 1, nil", n, err)
	}
	check(3, 2, 0)
}

func TestGetMonthlyStats(t *testing.T) {
	s := newStore(t)
	if sent, failed, err := s.GetMonthlyStats(); err != nil || sent != 0 || failed != 0 {
		t.Fatalf("empty store: %d, %d, %v", sent, failed, err)
	}

	now := time.Now()
	addRecord(t, s, "a", StatusSent, now)
	addRecord(t, s, "b", StatusFailed, now)
	addRecord(t, s, "c", StatusSent, now.AddDate(0, 0, -40)) // always an earlier month

	sent, failed, err := s.GetMonthlyStats()
	if err != nil {
		t.Fatal(err)
	}
	if sent != 1 || failed != 1 {
		t.Errorf("got %d sent, %d failed; want 1, 1", sent, failed)
	}
}

func TestGetAllBrokerStatuses(t *testing.T) {
	s := newStore(t)
	now := time.Now()
	addRecord(t, s, "a", StatusFailed, now.Add(-time.Hour))
	addRecord(t, s, "a", StatusSent, now)
	addRecord(t, s, "b", StatusFailed, now)

	statuses, err := s.GetAllBrokerStatuses()
	if err != nil {
		t.Fatal(err)
	}
	if len(statuses) != 2 {
		t.Fatalf("got %d brokers, want 2", len(statuses))
	}
	if a := statuses["a"]; a.Status != StatusSent || a.TotalSent != 2 || !a.LastSent.Equal(now) {
		t.Errorf("a = %+v", a)
	}
	if b := statuses["b"]; b.Status != StatusFailed || b.TotalSent != 1 {
		t.Errorf("b = %+v", b)
	}
}

func TestPipelineStatus(t *testing.T) {
	s := newStore(t)
	now := time.Now()
	addRecord(t, s, "a", StatusSent, now.Add(-time.Hour))
	addRecord(t, s, "a", StatusSent, now)
	addRecord(t, s, "b", StatusSent, now)

	if err := s.UpdatePipelineStatus("a", PipelineConfirmed); err != nil {
		t.Fatal(err)
	}
	stats, err := s.GetPipelineStats()
	if err != nil {
		t.Fatal(err)
	}
	// Only the latest request of each broker counts.
	want := map[PipelineStatus]int{PipelineConfirmed: 1, PipelineEmailSent: 1}
	if !maps.Equal(stats, want) {
		t.Errorf("got %v, want %v", stats, want)
	}
}

func TestBrokerResponses(t *testing.T) {
	s := newStore(t)
	received := time.Now().Add(-time.Hour)
	id := addResponse(t, s, BrokerResponse{
		BrokerID: "a", BrokerName: "A", ResponseType: "form_required", EmailFrom: "x@a.example",
		EmailSubject: "Your request", EmailBody: "body", FormURL: "https://a.example/form",
		Confidence: 0.4, NeedsReview: true, ReceivedAt: received,
	})
	addResponse(t, s, BrokerResponse{BrokerID: "b", ResponseType: "success", ReceivedAt: received})
	addResponse(t, s, BrokerResponse{BrokerID: "c", ResponseType: "form_required", ReceivedAt: received})

	filters := []struct {
		responseType string
		needsReview  bool
		limit, want  int
	}{
		{"", false, 10, 3},
		{"", false, 2, 2},
		{"form_required", false, 10, 2},
		{"", true, 10, 1},
		{"form_required", true, 10, 1},
		{"success", true, 10, 0},
	}
	for _, f := range filters {
		got, err := s.GetBrokerResponses(f.responseType, f.needsReview, f.limit)
		if err != nil {
			t.Fatal(err)
		}
		if len(got) != f.want {
			t.Errorf("GetBrokerResponses(%q, %v, %d): %d results, want %d", f.responseType, f.needsReview, f.limit, len(got), f.want)
		}
	}

	stats, err := s.GetResponseStats()
	if err != nil {
		t.Fatal(err)
	}
	if want := map[string]int{"form_required": 2, "success": 1}; !maps.Equal(stats, want) {
		t.Errorf("stats = %v, want %v", stats, want)
	}

	if r, err := s.FindBrokerResponseBySubject("b", "Your request"); err != nil || r != nil {
		t.Errorf("other broker: got %v, %v; want nil, nil", r, err)
	}
	found, err := s.FindBrokerResponseBySubject("a", "Your request")
	if err != nil {
		t.Fatal(err)
	}
	if found == nil || found.ID != id || found.FormURL != "https://a.example/form" || !found.NeedsReview {
		t.Fatalf("found = %+v", found)
	}

	if err := s.UpdateBrokerResponseClassification(id, "success", "", "https://a.example/ok", 0.9, false); err != nil {
		t.Fatal(err)
	}
	if err := s.UpdateBrokerResponseBody(id, "new body"); err != nil {
		t.Fatal(err)
	}
	all, err := s.GetAllBrokerResponses()
	if err != nil {
		t.Fatal(err)
	}
	var updated *BrokerResponse
	for i := range all {
		if all[i].ID == id {
			updated = &all[i]
		}
	}
	if updated == nil {
		t.Fatal("updated response not returned")
	}
	if updated.ResponseType != "success" || updated.FormURL != "" || updated.ConfirmURL != "https://a.example/ok" ||
		updated.Confidence != 0.9 || updated.NeedsReview || updated.EmailBody != "new body" {
		t.Errorf("updated = %+v", updated)
	}
	if !updated.ReceivedAt.Equal(received) || updated.CreatedAt.IsZero() {
		t.Errorf("times: received %v (want %v), created %v", updated.ReceivedAt, received, updated.CreatedAt)
	}

	if err := s.ClearBrokerResponses(); err != nil {
		t.Fatal(err)
	}
	if all, err := s.GetAllBrokerResponses(); err != nil || len(all) != 0 {
		t.Errorf("after clear: %d responses, %v", len(all), err)
	}
}

func TestPendingTasks(t *testing.T) {
	s := newStore(t)
	task := &PendingTask{
		BrokerID: "a", BrokerName: "A", TaskType: TaskCaptcha, FormURL: "https://a.example/form",
		ScreenshotPath: "/tmp/a.png", BrowserState: "{}", Notes: "note",
	}
	if err := s.AddPendingTask(task); err != nil {
		t.Fatal(err)
	}
	addTask(t, s, "b", TaskManualForm)
	skipped := addTask(t, s, "c", TaskCaptcha)

	if got, err := s.GetPendingTaskByID(9999); err != nil || got != nil {
		t.Errorf("unknown id: got %v, %v; want nil, nil", got, err)
	}
	got, err := s.GetPendingTaskByID(task.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Status != "pending" || got.FormURL != task.FormURL || got.ScreenshotPath != task.ScreenshotPath ||
		got.BrowserState != "{}" || got.Notes != "note" || got.OpenedAt.Valid || got.CompletedAt.Valid {
		t.Errorf("new task = %+v", got)
	}

	reload := func() *PendingTask {
		t.Helper()
		got, err := s.GetPendingTaskByID(task.ID)
		if err != nil {
			t.Fatal(err)
		}
		return got
	}
	if err := s.MarkTaskOpened(task.ID); err != nil {
		t.Fatal(err)
	}
	opened := reload().OpenedAt
	if !opened.Valid {
		t.Fatal("opened_at not set")
	}
	if err := s.MarkTaskOpened(task.ID); err != nil {
		t.Fatal(err)
	}
	if again := reload().OpenedAt; !again.Time.Equal(opened.Time) {
		t.Errorf("opened_at overwritten: %v then %v", opened.Time, again.Time)
	}

	if err := s.CompletePendingTask(task.ID, "completed"); err != nil {
		t.Fatal(err)
	}
	if err := s.CompletePendingTask(skipped, "skipped"); err != nil {
		t.Fatal(err)
	}
	if done := reload(); done.Status != "completed" || !done.CompletedAt.Valid {
		t.Errorf("completed task = %+v", done)
	}

	filters := []struct {
		taskType TaskType
		status   string
		want     int
	}{
		{"", "", 3},
		{TaskCaptcha, "", 2},
		{"", "pending", 1},
		{TaskCaptcha, "completed", 1},
		{TaskCaptcha, "pending", 0},
	}
	for _, f := range filters {
		tasks, err := s.GetPendingTasks(f.taskType, f.status)
		if err != nil {
			t.Fatal(err)
		}
		if len(tasks) != f.want {
			t.Errorf("GetPendingTasks(%q, %q): %d tasks, want %d", f.taskType, f.status, len(tasks), f.want)
		}
	}

	pending, completed, skippedCount, err := s.GetPendingTaskStats()
	if err != nil {
		t.Fatal(err)
	}
	if pending != 1 || completed != 1 || skippedCount != 1 {
		t.Errorf("stats = %d/%d/%d, want 1/1/1", pending, completed, skippedCount)
	}
}

func TestFormsWithStatus(t *testing.T) {
	s := newStore(t)
	now := time.Now()
	form := func(brokerID string) {
		addResponse(t, s, BrokerResponse{
			BrokerID: brokerID, ResponseType: "form_required",
			FormURL: "https://" + brokerID + ".example/form", ReceivedAt: now,
		})
	}

	form("pending")
	form("pending") // a broker appears once even with several emails
	addResponse(t, s, BrokerResponse{BrokerID: "no-form", ResponseType: "success", ReceivedAt: now})

	form("captcha")
	addTask(t, s, "captcha", TaskCaptcha)
	for broker, status := range map[string]string{"task-completed": "completed", "task-skipped": "skipped"} {
		form(broker)
		if err := s.CompletePendingTask(addTask(t, s, broker, TaskManualForm), status); err != nil {
			t.Fatal(err)
		}
	}
	for broker, status := range map[string]PipelineStatus{
		"form-filled": PipelineFormFilled,
		"failed":      PipelineFailed,
		"rejected":    PipelineRejected,
	} {
		form(broker)
		addRecord(t, s, broker, StatusSent, now)
		if err := s.UpdatePipelineStatus(broker, status); err != nil {
			t.Fatal(err)
		}
	}

	forms, err := s.GetFormsWithStatus()
	if err != nil {
		t.Fatal(err)
	}
	got := make(map[string]string)
	for _, f := range forms {
		got[f.BrokerID] = f.Status
	}
	want := map[string]string{
		"pending": "pending", "captcha": "captcha", "task-completed": "filled", "task-skipped": "skipped",
		"form-filled": "filled", "failed": "failed", "rejected": "skipped",
	}
	if !maps.Equal(got, want) || len(forms) != len(want) {
		t.Errorf("got %d forms %v, want %v", len(forms), got, want)
	}

	pending, filled, captcha, failed, skipped, err := s.GetFormStats()
	if err != nil {
		t.Fatal(err)
	}
	if pending != 1 || filled != 2 || captcha != 1 || failed != 1 || skipped != 2 {
		t.Errorf("stats = %d/%d/%d/%d/%d, want 1/2/1/1/2", pending, filled, captcha, failed, skipped)
	}
}

func TestReopenKeepsData(t *testing.T) {
	path := filepath.Join(t.TempDir(), "history.db")
	s, err := NewStore(path)
	if err != nil {
		t.Fatal(err)
	}
	addRecord(t, s, "a", StatusSent, time.Now())
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}

	s, err = NewStore(path)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if total, _, _, err := s.GetStats(); err != nil || total != 1 {
		t.Errorf("after reopening: %d records, %v", total, err)
	}
}

// Databases created before pipeline_status, opened_at and email_body existed
// must gain those columns without losing rows.
func TestMigrateOldDatabase(t *testing.T) {
	path := filepath.Join(t.TempDir(), "history.db")
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	_, err = db.Exec(`
	CREATE TABLE removal_requests (
		id INTEGER PRIMARY KEY AUTOINCREMENT, broker_id TEXT NOT NULL, broker_name TEXT NOT NULL,
		email TEXT NOT NULL, template TEXT NOT NULL, status TEXT NOT NULL, message_id TEXT, error TEXT,
		sent_at DATETIME, created_at DATETIME DEFAULT CURRENT_TIMESTAMP);
	CREATE TABLE broker_responses (
		id INTEGER PRIMARY KEY AUTOINCREMENT, broker_id TEXT NOT NULL, broker_name TEXT NOT NULL,
		response_type TEXT NOT NULL, email_from TEXT, email_subject TEXT, form_url TEXT, confirm_url TEXT,
		confidence REAL, needs_review INTEGER DEFAULT 0, received_at DATETIME, processed_at DATETIME,
		created_at DATETIME DEFAULT CURRENT_TIMESTAMP);
	CREATE TABLE pending_tasks (
		id INTEGER PRIMARY KEY AUTOINCREMENT, broker_id TEXT NOT NULL, broker_name TEXT NOT NULL,
		task_type TEXT NOT NULL, form_url TEXT, screenshot_path TEXT, browser_state TEXT, notes TEXT,
		status TEXT DEFAULT 'pending', created_at DATETIME DEFAULT CURRENT_TIMESTAMP, completed_at DATETIME);
	INSERT INTO removal_requests (broker_id, broker_name, email, template, status, sent_at)
		VALUES ('a', 'A', 'a@example.com', 'gdpr', 'sent', '2026-01-02 03:04:05');
	INSERT INTO broker_responses (broker_id, broker_name, response_type, email_from, email_subject, confidence)
		VALUES ('a', 'A', 'success', 'x@a.example', 'Done', 1);
	INSERT INTO pending_tasks (broker_id, broker_name, task_type) VALUES ('a', 'A', 'captcha');`)
	if err != nil {
		t.Fatal(err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}

	s, err := NewStore(path)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()

	stats, err := s.GetPipelineStats()
	if err != nil {
		t.Fatal(err)
	}
	if stats[PipelineEmailSent] != 1 {
		t.Errorf("pipeline stats = %v, want one email_sent", stats)
	}
	if r, err := s.GetAllBrokerResponses(); err != nil || len(r) != 1 || r[0].EmailSubject != "Done" {
		t.Errorf("responses = %+v, %v", r, err)
	}
	tasks, err := s.GetPendingTasks("", "")
	if err != nil || len(tasks) != 1 {
		t.Fatalf("tasks = %+v, %v", tasks, err)
	}
	if err := s.MarkTaskOpened(tasks[0].ID); err != nil {
		t.Errorf("opened_at missing after migration: %v", err)
	}
}
