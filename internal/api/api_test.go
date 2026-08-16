package api_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"zhuchang/internal/api"
	"zhuchang/internal/report"
	"zhuchang/internal/seed"
)

// server builds a server over the demonstration farm.
func server(t *testing.T) *api.Server {
	t.Helper()
	st, err := seed.Load()
	if err != nil {
		t.Fatalf("load the demonstration farm: %v", err)
	}
	return api.New(api.Deps{Store: st, Report: report.New(st)})
}

// promptly is how long any one request may take. Everything is in memory, so a
// request that has not been answered in this long is not slow, it is stuck.
const promptly = 3 * time.Second

// answer serves one request under a watchdog and hands back the recorder.
//
// A handler that never returns would otherwise hang the whole run until the test
// binary's own timeout killed it, which says nothing about which route went wrong.
func answer(t *testing.T, s *api.Server, req *http.Request) *httptest.ResponseRecorder {
	t.Helper()
	rec := httptest.NewRecorder()
	done := make(chan struct{})
	go func() {
		s.ServeHTTP(rec, req)
		close(done)
	}()
	select {
	case <-done:
		return rec
	case <-time.After(promptly):
		t.Fatalf("%s %s was not answered within %s", req.Method, req.URL, promptly)
		return nil
	}
}

// get asks for a path with the headers a scoped call needs.
func get(t *testing.T, s *api.Server, path string, into any) int {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, path, nil)
	req.Header.Set("X-Actor", "test")
	rec := answer(t, s, req)
	if into != nil && rec.Code == http.StatusOK {
		if err := json.Unmarshal(rec.Body.Bytes(), into); err != nil {
			t.Fatalf("read the answer to %s: %v (%s)", path, err, rec.Body.String())
		}
	}
	return rec.Code
}

// bare asks for a path with no headers at all.
func bare(t *testing.T, s *api.Server, method, path string) int {
	t.Helper()
	return answer(t, s, httptest.NewRequest(method, path, nil)).Code
}

func TestHealthzRoute(t *testing.T) {
	s := server(t)
	var body map[string]any
	if code := get(t, s, "/healthz", &body); code != http.StatusOK {
		t.Fatalf("GET /healthz answered %d", code)
	}
	if body["ok"] != true {
		t.Errorf("the answer says ok=%v", body["ok"])
	}
}

func TestBookRoutes(t *testing.T) {
	s := server(t)
	for _, c := range []struct {
		path string
		want int
	}{
		{"/api/barns", 5},
		{"/api/pens", 16},
		{"/api/sows", 12},
		{"/api/batches", 7},
		{"/api/feeds", 5},
		{"/api/pens?barn=B-04", 4},
		{"/api/sows?stage=pregnant", 3},
		{"/api/batches?open=1", 6},
	} {
		var rows []map[string]any
		if code := get(t, s, c.path, &rows); code != http.StatusOK {
			t.Errorf("GET %s answered %d", c.path, code)
			continue
		}
		if len(rows) != c.want {
			t.Errorf("GET %s gave %d row(s), want %d", c.path, len(rows), c.want)
		}
	}
}

func TestOneOfEachRoute(t *testing.T) {
	s := server(t)
	for _, path := range []string{
		"/api/barns/B-01", "/api/pens/P-101", "/api/sows/S-001", "/api/batches/L-2601",
	} {
		if code := get(t, s, path, nil); code != http.StatusOK {
			t.Errorf("GET %s answered %d", path, code)
		}
	}
	for _, path := range []string{
		"/api/barns/B-99", "/api/pens/P-999", "/api/sows/S-999", "/api/batches/L-9999",
	} {
		if code := get(t, s, path, nil); code != http.StatusNotFound {
			t.Errorf("GET %s answered %d, want 404", path, code)
		}
	}
}

func TestOverviewRoute(t *testing.T) {
	s := server(t)
	var body struct {
		Head            int   `json:"head"`
		Capacity        int   `json:"capacity"`
		FillPermille    int64 `json:"fill_permille"`
		SurvivePermille int64 `json:"survive_permille"`
		FeedPerGain     int64 `json:"feed_per_gain"`
		Holds           int   `json:"holds"`
		Ready           int   `json:"ready"`
	}
	if code := get(t, s, "/api/report/overview?days=60", &body); code != http.StatusOK {
		t.Fatalf("GET /api/report/overview answered %d", code)
	}
	if body.Head != 554 || body.Capacity != 1176 {
		t.Errorf("the overview says %d head of %d, want 554 of 1176", body.Head, body.Capacity)
	}
	if body.FillPermille != 471 {
		t.Errorf("the overview says %d per mille full, want 471", body.FillPermille)
	}
	if body.SurvivePermille != 965 {
		t.Errorf("the overview says %d per mille survive, want 965", body.SurvivePermille)
	}
	if body.FeedPerGain != 3391 {
		t.Errorf("the overview says a feed to gain of %d, want 3391", body.FeedPerGain)
	}
	if body.Holds != 4 || body.Ready != 3 {
		t.Errorf("the overview says %d held and %d ready, want 4 and 3", body.Holds, body.Ready)
	}
}

func TestReportRoutes(t *testing.T) {
	s := server(t)
	for _, path := range []string{
		"/api/report/standing",
		"/api/report/pens",
		"/api/report/growth",
		"/api/report/losses",
		"/api/report/sales?days=60",
		"/api/report/withdrawal",
		"/api/report/ready",
		"/api/report/batches",
		"/api/report/sows",
		"/api/batches/L-2603/card",
		"/api/batches/L-2601/book",
	} {
		if code := get(t, s, path, nil); code != http.StatusOK {
			t.Errorf("GET %s answered %d", path, code)
		}
	}
}

func TestPagedRoutes(t *testing.T) {
	s := server(t)
	var body struct {
		Rows []map[string]any `json:"rows"`
		Cut  struct {
			Number int `json:"number"`
			Rows   int `json:"rows"`
			Total  int `json:"total"`
			Pages  int `json:"pages"`
		} `json:"cut"`
	}
	if code := get(t, s, "/api/report/batches?page=2&size=3", &body); code != http.StatusOK {
		t.Fatalf("GET the second page of the batch board answered %d", code)
	}
	if body.Cut.Number != 2 || body.Cut.Rows != 3 || body.Cut.Total != 7 || body.Cut.Pages != 3 {
		t.Errorf("the second page is %+v", body.Cut)
	}

	// A page past the end of a board is an empty page, not a failure.
	for _, path := range []string{
		"/api/report/batches?page=9&size=3",
		"/api/report/sows?page=9&size=5",
		"/api/report/batches?page=1000&size=1",
	} {
		var empty struct {
			Rows []map[string]any `json:"rows"`
		}
		if code := get(t, s, path, &empty); code != http.StatusOK {
			t.Errorf("GET %s answered %d, want 200", path, code)
			continue
		}
		if len(empty.Rows) != 0 {
			t.Errorf("GET %s gave %d row(s), want none", path, len(empty.Rows))
		}
	}
}

func TestScopeRefusals(t *testing.T) {
	s := server(t)
	for _, path := range []string{
		"/api/report/overview", "/api/report/standing", "/api/report/batches",
	} {
		if code := bare(t, s, http.MethodGet, path); code != http.StatusForbidden {
			t.Errorf("GET %s with no headers answered %d, want 403", path, code)
		}
	}
	if code := get(t, s, "/api/report/overview?days=nonsense", nil); code != http.StatusBadRequest {
		t.Errorf("a days that is not a number answered %d, want 400", code)
	}
	if code := get(t, s, "/api/report/batches?page=-1", nil); code != http.StatusBadRequest {
		t.Errorf("a page below one answered %d, want 400", code)
	}
}

func TestWithdrawalRoute(t *testing.T) {
	s := server(t)
	var body struct {
		Looked  int `json:"looked"`
		Clear   int `json:"clear"`
		Buckets []struct {
			Code  string `json:"code"`
			Count int    `json:"count"`
		} `json:"buckets"`
	}
	if code := get(t, s, "/api/report/withdrawal", &body); code != http.StatusOK {
		t.Fatalf("GET /api/report/withdrawal answered %d", code)
	}
	if body.Looked != 7 || body.Clear != 3 {
		t.Errorf("the sweep looked at %d and cleared %d, want 7 and 3", body.Looked, body.Clear)
	}
	if len(body.Buckets) != 2 {
		t.Fatalf("the sweep holds %d bucket(s), want 2", len(body.Buckets))
	}
	if body.Buckets[0].Code != "WITHDRAWAL" || body.Buckets[0].Count != 3 {
		t.Errorf("the first bucket is %s with %d", body.Buckets[0].Code, body.Buckets[0].Count)
	}
	if body.Buckets[1].Code != "INTERNAL" || body.Buckets[1].Count != 1 {
		t.Errorf("the second bucket is %s with %d", body.Buckets[1].Code, body.Buckets[1].Count)
	}
}

func TestMoveRoutes(t *testing.T) {
	s := server(t)
	req := httptest.NewRequest(http.MethodPost, "/api/sows/S-005/move?pen=P-103", nil)
	req.Header.Set("X-Actor", "test")
	rec := answer(t, s, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("moving a sow answered %d (%s)", rec.Code, rec.Body.String())
	}
	var one map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &one); err != nil {
		t.Fatalf("read the answer: %v", err)
	}
	if one["pen_id"] != "P-103" {
		t.Errorf("the sow stands in %v, want P-103", one["pen_id"])
	}

	req = httptest.NewRequest(http.MethodPost, "/api/batches/L-2605/move?pen=P-404", nil)
	req.Header.Set("X-Actor", "test")
	rec = answer(t, s, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("moving a batch answered %d (%s)", rec.Code, rec.Body.String())
	}

	if code := bare(t, s, http.MethodPost, "/api/sows/S-005/move?pen=P-103"); code != http.StatusForbidden {
		t.Errorf("moving a sow with no headers answered %d, want 403", code)
	}
	req = httptest.NewRequest(http.MethodPost, "/api/sows/S-005/move", nil)
	req.Header.Set("X-Actor", "test")
	rec = answer(t, s, req)
	if rec.Code != http.StatusBadRequest {
		t.Errorf("moving a sow with no pen answered %d, want 400", rec.Code)
	}
}

func TestBarnHeader(t *testing.T) {
	s := server(t)
	req := httptest.NewRequest(http.MethodGet, "/api/report/standing", nil)
	req.Header.Set("X-Actor", "test")
	req.Header.Set("X-Barn", "B-03")
	rec := answer(t, s, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("the standing of one barn answered %d", rec.Code)
	}
	var body struct {
		Barns []map[string]any `json:"barns"`
		Head  int              `json:"head"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("read the answer: %v", err)
	}
	if len(body.Barns) != 1 {
		t.Errorf("the standing of B-03 holds %d barn(s), want 1", len(body.Barns))
	}
	if body.Head != 238 {
		t.Errorf("B-03 holds %d head, want 238", body.Head)
	}
}

func TestUnknownRoute(t *testing.T) {
	s := server(t)
	if code := get(t, s, "/api/nonsense", nil); code != http.StatusNotFound {
		t.Errorf("an unknown route answered %d, want 404", code)
	}
}
