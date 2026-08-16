// Package api puts the farm ledger behind HTTP.
//
// The service has no authentication of its own: the X-Actor header only says who is
// asking, for the books, and X-Barn narrows a query to one barn. It is meant for
// local and in-container use.
package api

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"time"

	"zhuchang/internal/errs"
	"zhuchang/internal/model"
	"zhuchang/internal/page"
	"zhuchang/internal/report"
	"zhuchang/internal/scope"
	"zhuchang/internal/store"
)

// Deps is what the server needs to answer a request.
type Deps struct {
	// Store is the farm's books.
	Store *store.Store
	// Report builds the reports.
	Report *report.Service
}

// Server answers the requests.
type Server struct {
	deps Deps
	mux  *http.ServeMux
}

// New builds a server.
func New(deps Deps) *Server {
	s := &Server{deps: deps, mux: http.NewServeMux()}
	s.routes()
	return s
}

// ServeHTTP answers one request, turning a panic into a 500.
func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	defer func() {
		if v := recover(); v != nil {
			w.Header().Set("Content-Type", "application/json; charset=utf-8")
			w.WriteHeader(http.StatusInternalServerError)
			_ = json.NewEncoder(w).Encode(map[string]any{
				"code":   errs.CodeInternal,
				"detail": "the ledger could not answer that",
			})
		}
	}()
	s.mux.ServeHTTP(w, r)
}

// routes lays the routes out.
func (s *Server) routes() {
	s.mux.HandleFunc("GET /healthz", s.healthz)

	s.mux.HandleFunc("GET /api/barns", s.listBarns)
	s.mux.HandleFunc("GET /api/barns/{id}", s.getBarn)
	s.mux.HandleFunc("GET /api/pens", s.listPens)
	s.mux.HandleFunc("GET /api/pens/{id}", s.getPen)
	s.mux.HandleFunc("GET /api/sows", s.listSows)
	s.mux.HandleFunc("GET /api/sows/{id}", s.getSow)
	s.mux.HandleFunc("GET /api/batches", s.listBatches)
	s.mux.HandleFunc("GET /api/batches/{id}", s.getBatch)
	s.mux.HandleFunc("GET /api/feeds", s.listFeeds)

	s.mux.HandleFunc("GET /api/report/overview", s.overview)
	s.mux.HandleFunc("GET /api/report/standing", s.standing)
	s.mux.HandleFunc("GET /api/report/pens", s.reportPens)
	s.mux.HandleFunc("GET /api/report/batches", s.reportBatches)
	s.mux.HandleFunc("GET /api/report/sows", s.reportSows)
	s.mux.HandleFunc("GET /api/report/growth", s.growth)
	s.mux.HandleFunc("GET /api/report/losses", s.losses)
	s.mux.HandleFunc("GET /api/report/sales", s.sales)
	s.mux.HandleFunc("GET /api/report/withdrawal", s.withdrawal)
	s.mux.HandleFunc("GET /api/report/ready", s.ready)

	s.mux.HandleFunc("GET /api/batches/{id}/card", s.card)
	s.mux.HandleFunc("GET /api/batches/{id}/book", s.book)

	s.mux.HandleFunc("POST /api/sows/{id}/move", s.moveSow)
	s.mux.HandleFunc("POST /api/batches/{id}/move", s.moveBatch)
}

// write answers with a body.
func write(w http.ResponseWriter, code int, body any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(body)
}

// writeErr answers with a failure.
func writeErr(w http.ResponseWriter, err error) {
	write(w, errs.StatusOf(err), map[string]any{
		"code":   errs.CodeOf(err),
		"detail": err.Error(),
	})
}

// healthz says the server is up.
func (s *Server) healthz(w http.ResponseWriter, r *http.Request) {
	write(w, http.StatusOK, map[string]any{
		"ok":  true,
		"now": model.Stamp(s.deps.Store.Now()),
	})
}

// scoped builds the terms of a query out of the request.
//
// The handler defers the cancel function that comes back with the terms.
func (s *Server) scoped(w http.ResponseWriter, r *http.Request) (held, bool) {
	actor := r.Header.Get("X-Actor")
	if actor == "" {
		writeErr(w, errs.New(errs.CodeNoScope, "this call needs an X-Actor header"))
		return held{}, false
	}
	now := s.deps.Store.Now()
	span := scope.Span{
		From: model.StartOfDay(now).AddDate(0, 0, -30),
		To:   model.StartOfDay(now).AddDate(0, 0, 1),
	}
	if raw := r.URL.Query().Get("days"); raw != "" {
		days, err := strconv.Atoi(raw)
		if err != nil || days <= 0 {
			writeErr(w, errs.New(errs.CodeBadRequest, "days=%q is not a number of days", raw))
			return held{}, false
		}
		span.From = span.To.AddDate(0, 0, -days)
	}
	ctx, cancel, err := scope.Of(r.Context(), r.Header.Get("X-Barn"), span, actor, true)
	if err != nil {
		writeErr(w, err)
		return held{}, false
	}
	return held{ctx: ctx, cancel: cancel}, true
}

// held is a context carrying the terms of a query, and the cancel function that goes
// with its deadline.
type held struct {
	ctx    context.Context
	cancel context.CancelFunc
}

// asked reads a page request off the query string.
func asked(r *http.Request) (page.Ask, error) {
	out := page.Ask{}
	if raw := r.URL.Query().Get("page"); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil {
			return page.Ask{}, errs.New(errs.CodeBadRequest, "page=%q is not a page", raw)
		}
		out.Number = n
	}
	if raw := r.URL.Query().Get("size"); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil {
			return page.Ask{}, errs.New(errs.CodeBadRequest, "size=%q is not a page size", raw)
		}
		out.Size = n
	}
	return out, nil
}

// listBarns answers with the barns.
func (s *Server) listBarns(w http.ResponseWriter, r *http.Request) {
	write(w, http.StatusOK, s.deps.Store.ListBarns())
}

// getBarn answers with one barn.
func (s *Server) getBarn(w http.ResponseWriter, r *http.Request) {
	one, err := s.deps.Store.Barn(r.PathValue("id"))
	if err != nil {
		writeErr(w, err)
		return
	}
	write(w, http.StatusOK, one)
}

// listPens answers with the pens.
func (s *Server) listPens(w http.ResponseWriter, r *http.Request) {
	write(w, http.StatusOK, s.deps.Store.ListPens(store.PenFilter{
		BarnID: r.URL.Query().Get("barn"),
	}))
}

// getPen answers with one pen.
func (s *Server) getPen(w http.ResponseWriter, r *http.Request) {
	one, err := s.deps.Store.Pen(r.PathValue("id"))
	if err != nil {
		writeErr(w, err)
		return
	}
	write(w, http.StatusOK, one)
}

// listSows answers with the sows.
func (s *Server) listSows(w http.ResponseWriter, r *http.Request) {
	write(w, http.StatusOK, s.deps.Store.ListSows(store.SowFilter{
		BarnID: r.URL.Query().Get("barn"),
		PenID:  r.URL.Query().Get("pen"),
		Stage:  model.Stage(r.URL.Query().Get("stage")),
	}))
}

// getSow answers with one sow.
func (s *Server) getSow(w http.ResponseWriter, r *http.Request) {
	one, err := s.deps.Store.Sow(r.PathValue("id"))
	if err != nil {
		writeErr(w, err)
		return
	}
	write(w, http.StatusOK, one)
}

// listBatches answers with the batches.
func (s *Server) listBatches(w http.ResponseWriter, r *http.Request) {
	write(w, http.StatusOK, s.deps.Store.ListBatches(store.BatchFilter{
		BarnID: r.URL.Query().Get("barn"),
		PenID:  r.URL.Query().Get("pen"),
		Open:   r.URL.Query().Get("open") == "1",
	}))
}

// getBatch answers with one batch.
func (s *Server) getBatch(w http.ResponseWriter, r *http.Request) {
	one, err := s.deps.Store.Batch(r.PathValue("id"))
	if err != nil {
		writeErr(w, err)
		return
	}
	write(w, http.StatusOK, one)
}

// listFeeds answers with the rations.
func (s *Server) listFeeds(w http.ResponseWriter, r *http.Request) {
	write(w, http.StatusOK, s.deps.Store.ListFeeds())
}

// overview answers with the shape of the whole farm.
func (s *Server) overview(w http.ResponseWriter, r *http.Request) {
	held, ok := s.scoped(w, r)
	if !ok {
		return
	}
	defer held.cancel()
	out, err := s.deps.Report.Of(held.ctx)
	if err != nil {
		writeErr(w, err)
		return
	}
	write(w, http.StatusOK, out)
}

// standing answers with the stock board.
func (s *Server) standing(w http.ResponseWriter, r *http.Request) {
	held, ok := s.scoped(w, r)
	if !ok {
		return
	}
	defer held.cancel()
	out, err := s.deps.Report.Standing(held.ctx)
	if err != nil {
		writeErr(w, err)
		return
	}
	write(w, http.StatusOK, out)
}

// reportPens answers with the pen board.
func (s *Server) reportPens(w http.ResponseWriter, r *http.Request) {
	held, ok := s.scoped(w, r)
	if !ok {
		return
	}
	defer held.cancel()
	out, err := s.deps.Report.Pens(held.ctx)
	if err != nil {
		writeErr(w, err)
		return
	}
	write(w, http.StatusOK, out)
}

// reportBatches answers with one page of the batch board.
func (s *Server) reportBatches(w http.ResponseWriter, r *http.Request) {
	held, ok := s.scoped(w, r)
	if !ok {
		return
	}
	defer held.cancel()
	ask, err := asked(r)
	if err != nil {
		writeErr(w, err)
		return
	}
	out, err := s.deps.Report.Batches(held.ctx, ask)
	if err != nil {
		writeErr(w, err)
		return
	}
	write(w, http.StatusOK, out)
}

// reportSows answers with one page of the sow board.
func (s *Server) reportSows(w http.ResponseWriter, r *http.Request) {
	held, ok := s.scoped(w, r)
	if !ok {
		return
	}
	defer held.cancel()
	ask, err := asked(r)
	if err != nil {
		writeErr(w, err)
		return
	}
	out, err := s.deps.Report.SowBoard(held.ctx, ask, model.Stage(r.URL.Query().Get("stage")))
	if err != nil {
		writeErr(w, err)
		return
	}
	write(w, http.StatusOK, out)
}

// growth answers with the growth roll.
func (s *Server) growth(w http.ResponseWriter, r *http.Request) {
	held, ok := s.scoped(w, r)
	if !ok {
		return
	}
	defer held.cancel()
	out, err := s.deps.Report.Growth(held.ctx)
	if err != nil {
		writeErr(w, err)
		return
	}
	write(w, http.StatusOK, out)
}

// losses answers with the losses by reason.
func (s *Server) losses(w http.ResponseWriter, r *http.Request) {
	held, ok := s.scoped(w, r)
	if !ok {
		return
	}
	defer held.cancel()
	out, err := s.deps.Report.Losses(held.ctx)
	if err != nil {
		writeErr(w, err)
		return
	}
	write(w, http.StatusOK, out)
}

// sales answers with the sale sheet.
func (s *Server) sales(w http.ResponseWriter, r *http.Request) {
	held, ok := s.scoped(w, r)
	if !ok {
		return
	}
	defer held.cancel()
	out, err := s.deps.Report.Sheet(held.ctx)
	if err != nil {
		writeErr(w, err)
		return
	}
	write(w, http.StatusOK, out)
}

// withdrawal answers with the medicine sweep.
func (s *Server) withdrawal(w http.ResponseWriter, r *http.Request) {
	held, ok := s.scoped(w, r)
	if !ok {
		return
	}
	defer held.cancel()
	out, err := s.deps.Report.Swept(held.ctx)
	if err != nil {
		writeErr(w, err)
		return
	}
	write(w, http.StatusOK, out)
}

// ready answers with the batches that may go to market now.
func (s *Server) ready(w http.ResponseWriter, r *http.Request) {
	held, ok := s.scoped(w, r)
	if !ok {
		return
	}
	defer held.cancel()
	out, err := s.deps.Report.Ready(held.ctx)
	if err != nil {
		writeErr(w, err)
		return
	}
	write(w, http.StatusOK, out)
}

// card answers with one batch's growth card.
func (s *Server) card(w http.ResponseWriter, r *http.Request) {
	held, ok := s.scoped(w, r)
	if !ok {
		return
	}
	defer held.cancel()
	out, err := s.deps.Report.Card(held.ctx, r.PathValue("id"))
	if err != nil {
		writeErr(w, err)
		return
	}
	write(w, http.StatusOK, out)
}

// book answers with one batch's medicine book.
func (s *Server) book(w http.ResponseWriter, r *http.Request) {
	held, ok := s.scoped(w, r)
	if !ok {
		return
	}
	defer held.cancel()
	out, err := s.deps.Report.Book(held.ctx, r.PathValue("id"))
	if err != nil {
		writeErr(w, err)
		return
	}
	write(w, http.StatusOK, out)
}

// moveSow moves a sow into another pen.
func (s *Server) moveSow(w http.ResponseWriter, r *http.Request) {
	if r.Header.Get("X-Actor") == "" {
		writeErr(w, errs.New(errs.CodeNoScope, "this call needs an X-Actor header"))
		return
	}
	pen := r.URL.Query().Get("pen")
	if pen == "" {
		writeErr(w, errs.New(errs.CodeBadRequest, "a move with no pen"))
		return
	}
	if err := s.deps.Store.MoveSow(r.PathValue("id"), pen); err != nil {
		writeErr(w, err)
		return
	}
	one, err := s.deps.Store.Sow(r.PathValue("id"))
	if err != nil {
		writeErr(w, err)
		return
	}
	write(w, http.StatusOK, one)
}

// moveBatch moves a batch into another pen.
func (s *Server) moveBatch(w http.ResponseWriter, r *http.Request) {
	if r.Header.Get("X-Actor") == "" {
		writeErr(w, errs.New(errs.CodeNoScope, "this call needs an X-Actor header"))
		return
	}
	pen := r.URL.Query().Get("pen")
	if pen == "" {
		writeErr(w, errs.New(errs.CodeBadRequest, "a move with no pen"))
		return
	}
	if err := s.deps.Store.MoveBatch(r.PathValue("id"), pen); err != nil {
		writeErr(w, err)
		return
	}
	one, err := s.deps.Store.Batch(r.PathValue("id"))
	if err != nil {
		writeErr(w, err)
		return
	}
	write(w, http.StatusOK, one)
}

// Serve runs the server until the process is stopped.
func Serve(addr string, deps Deps) error {
	srv := &http.Server{
		Addr:              addr,
		Handler:           New(deps),
		ReadHeaderTimeout: 5 * time.Second,
	}
	fmt.Printf("zhuchang 在 %s 上听着\n", addr)
	return srv.ListenAndServe()
}
