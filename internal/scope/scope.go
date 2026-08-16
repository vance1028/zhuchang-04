// Package scope carries the terms of a query on a context: which barn, which span
// of days, who is asking, and how long the work may take.
//
// The context handed back is derived from the caller's with a deadline on it, and
// the cancel function that comes with that deadline belongs to whoever finishes the
// work, not to the function that built the context. Cancelling it here, on the way
// out, would hand the caller a context that is already done: every read that
// follows would refuse before it started. The cancel function is therefore handed
// back alongside the context so the caller can defer it around the work.
package scope

import (
	"context"
	"strings"
	"time"

	"zhuchang/internal/errs"
	"zhuchang/internal/model"
)

// Window is how long a scoped piece of work may take.
const Window = 5 * time.Second

// Span is a run of days the query covers, from midnight to midnight.
type Span struct {
	// From is the first instant the span covers.
	From time.Time `json:"from"`
	// To is the first instant after the span.
	To time.Time `json:"to"`
}

// Fit checks a span over.
func (s Span) Fit() error {
	if s.From.IsZero() || s.To.IsZero() {
		return errs.New(errs.CodeBadRequest, "a span with no ends")
	}
	if !s.To.After(s.From) {
		return errs.New(errs.CodeBadRequest, "a span from %s to %s",
			model.Stamp(s.From), model.Stamp(s.To))
	}
	return nil
}

// Days is how many days the span covers.
func (s Span) Days() int {
	return model.Days(s.From, s.To)
}

// Holds reports whether an instant falls inside the span.
func (s Span) Holds(t time.Time) bool {
	return !t.Before(s.From) && t.Before(s.To)
}

// Label prints the span the way every listing prints it.
func (s Span) Label() string {
	return model.DayLabel(s.From) + "~" + model.DayLabel(s.To)
}

// Terms is what a query runs under.
type Terms struct {
	// BarnID narrows the query to one barn; empty means the whole farm.
	BarnID string `json:"barn_id"`
	// Span is the run of days the query covers.
	Span Span `json:"span"`
	// Actor is who is asking, for the books.
	Actor string `json:"actor"`
	// Raw says the caller may see individual animals rather than only totals.
	Raw bool `json:"raw"`
}

// Fit checks the terms over.
func (t Terms) Fit() error {
	if strings.TrimSpace(t.Actor) == "" {
		return errs.New(errs.CodeNoScope, "terms with nobody asking")
	}
	return t.Span.Fit()
}

// Label prints the terms the way every listing prints them.
func (t Terms) Label() string {
	where := "全场"
	if t.BarnID != "" {
		where = t.BarnID
	}
	return where + " " + t.Span.Label()
}

// key is the type the terms are filed under on a context.
//
// It is unexported and declared only here, so nothing outside this package can name
// it and no other key can collide with it.
type key struct{}

// Of builds the terms of a query and puts them on a context.
//
// The context comes back with a deadline on it and the cancel function that goes
// with that deadline comes back alongside it: the work has not been done yet, so
// the deadline must still be live when the caller starts reading.
func Of(ctx context.Context, barnID string, span Span, actor string, raw bool) (
	context.Context, context.CancelFunc, error,
) {
	terms := Terms{BarnID: barnID, Span: span, Actor: actor, Raw: raw}
	if err := terms.Fit(); err != nil {
		return nil, nil, err
	}
	if ctx == nil {
		ctx = context.Background()
	}
	held, cancel := context.WithTimeout(ctx, Window)
	return context.WithValue(held, key{}, terms), cancel, nil
}

// With puts already built terms on a context, without a deadline.
func With(ctx context.Context, terms Terms) context.Context {
	if ctx == nil {
		ctx = context.Background()
	}
	return context.WithValue(ctx, key{}, terms)
}

// Read takes the terms back off a context.
func Read(ctx context.Context) (Terms, error) {
	if ctx == nil {
		return Terms{}, errs.New(errs.CodeNoScope, "no context at all")
	}
	if err := ctx.Err(); err != nil {
		return Terms{}, errs.Wrap(errs.CodeNoScope, err, "the query was already over")
	}
	held, ok := ctx.Value(key{}).(Terms)
	if !ok {
		return Terms{}, errs.New(errs.CodeNoScope, "the context carries no terms")
	}
	if err := held.Fit(); err != nil {
		return Terms{}, err
	}
	return held, nil
}

// Carries reports whether a context carries terms that are still good.
func Carries(ctx context.Context) bool {
	_, err := Read(ctx)
	return err == nil
}

// Narrow puts a narrower span on the terms a context already carries.
func Narrow(ctx context.Context, span Span) (context.Context, error) {
	held, err := Read(ctx)
	if err != nil {
		return nil, err
	}
	held.Span = span
	if err := held.Fit(); err != nil {
		return nil, err
	}
	return With(ctx, held), nil
}

// Barn narrows the terms a context already carries to one barn.
func Barn(ctx context.Context, barnID string) (context.Context, error) {
	held, err := Read(ctx)
	if err != nil {
		return nil, err
	}
	held.BarnID = barnID
	return With(ctx, held), nil
}
