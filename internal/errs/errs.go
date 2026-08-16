// Package errs is the one kind of failure the farm ledger reports.
//
// Every failure carries a code, and a failure may carry the failure underneath it.
package errs

import (
	"errors"
	"fmt"
	"sort"
	"strings"
)

// Code says what kind of failure this is.
type Code string

// The codes the ledger knows.
const (
	// CodeBadRequest is a request the ledger cannot make sense of.
	CodeBadRequest Code = "BAD_REQUEST"
	// CodeNotFound is something the caller named that is not on the books.
	CodeNotFound Code = "NOT_FOUND"
	// CodeNoScope is a query with no terms on the context.
	CodeNoScope Code = "NO_SCOPE"
	// CodeFull is a pen or a barn with no room left.
	CodeFull Code = "FULL"
	// CodeWithdrawal is a pig still inside a medicine's withdrawal period.
	CodeWithdrawal Code = "WITHDRAWAL"
	// CodeNoRows is a query that found nothing to work with.
	CodeNoRows Code = "NO_ROWS"
	// CodeInternal is a failure with no better code.
	CodeInternal Code = "INTERNAL"
)

// codes is every code, in the order the ledger lists them.
var codes = []Code{
	CodeBadRequest, CodeNotFound, CodeNoScope, CodeFull,
	CodeWithdrawal, CodeNoRows, CodeInternal,
}

// Codes hands back every code the ledger knows.
func Codes() []Code {
	out := make([]Code, len(codes))
	copy(out, codes)
	return out
}

// Known reports whether the code is one the ledger knows.
func Known(code Code) bool {
	for _, one := range codes {
		if one == code {
			return true
		}
	}
	return false
}

// status maps a code to the HTTP status the server answers with.
var status = map[Code]int{
	CodeBadRequest: 400,
	CodeNotFound:   404,
	CodeNoScope:    403,
	CodeFull:       409,
	CodeWithdrawal: 409,
	CodeNoRows:     409,
	CodeInternal:   500,
}

// Sentinels stand for a code on their own.
var (
	ErrBadRequest = errors.New("the ledger cannot make sense of that")
	ErrNotFound   = errors.New("that is not on the books")
	ErrNoScope    = errors.New("this call needs the terms of a query")
	ErrFull       = errors.New("there is no room left")
	ErrWithdrawal = errors.New("that pig is still inside a withdrawal period")
	ErrNoRows     = errors.New("there is nothing to work with")
	ErrInternal   = errors.New("something went wrong inside the ledger")
)

// sentinels ties each code to the error that stands for it.
var sentinels = map[Code]error{
	CodeBadRequest: ErrBadRequest,
	CodeNotFound:   ErrNotFound,
	CodeNoScope:    ErrNoScope,
	CodeFull:       ErrFull,
	CodeWithdrawal: ErrWithdrawal,
	CodeNoRows:     ErrNoRows,
	CodeInternal:   ErrInternal,
}

// Sentinel hands back the error that stands for a code.
func Sentinel(code Code) error {
	if e, ok := sentinels[code]; ok {
		return e
	}
	return ErrInternal
}

// Fault is one failure: a code, what happened, and possibly the failure
// underneath it.
type Fault struct {
	// Code says what kind of failure this is.
	Code Code
	// What is the sentence the ledger prints.
	What string
	// Cause is the failure this one grew out of, or nil.
	Cause error
}

// Error prints the code, the sentence, and the failure underneath.
func (f *Fault) Error() string {
	if f == nil {
		return "<no failure>"
	}
	if f.Cause != nil {
		return fmt.Sprintf("%s: %s: %v", f.Code, f.What, f.Cause)
	}
	return fmt.Sprintf("%s: %s", f.Code, f.What)
}

// Unwrap hands back the failure this one grew out of.
func (f *Fault) Unwrap() error {
	if f == nil {
		return nil
	}
	return f.Cause
}

// Is answers whether this fault counts as the target.
func (f *Fault) Is(target error) bool {
	if f == nil || target == nil {
		return false
	}
	var other *Fault
	if errors.As(target, &other) {
		return other != nil && f.Code == other.Code
	}
	return target == sentinels[f.Code]
}

// New builds a failure with a code.
func New(code Code, format string, args ...any) error {
	if !Known(code) {
		code = CodeInternal
	}
	return &Fault{Code: code, What: fmt.Sprintf(format, args...)}
}

// Wrap builds a failure that carries the failure underneath it.
func Wrap(code Code, cause error, format string, args ...any) error {
	if cause == nil {
		return New(code, format, args...)
	}
	if !Known(code) {
		code = CodeInternal
	}
	return &Fault{Code: code, What: fmt.Sprintf(format, args...), Cause: cause}
}

// As takes a *Fault out of a chain of failures.
//
// It reports whether one was there, and the caller has to look at that report
// before reading anything off what came back: a chain that carries no fault of
// ours leaves the pointer exactly as it was, which is nil.
func As(err error) (*Fault, bool) {
	var out *Fault
	if err == nil {
		return nil, false
	}
	if !errors.As(err, &out) {
		return nil, false
	}
	return out, out != nil
}

// CodeOf reads the code off a failure, walking the chain to find one.
func CodeOf(err error) Code {
	if err == nil {
		return ""
	}
	if f, ok := As(err); ok {
		return f.Code
	}
	for code, sentinel := range sentinels {
		if errors.Is(err, sentinel) {
			return code
		}
	}
	return CodeInternal
}

// StatusOf works out the HTTP status a failure should be answered with.
func StatusOf(err error) int {
	if err == nil {
		return 200
	}
	if code, ok := status[CodeOf(err)]; ok {
		return code
	}
	return 500
}

// SameKind reports whether two failures are the same kind.
func SameKind(a, b error) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	return CodeOf(a) == CodeOf(b)
}

// Deepest walks to the bottom of a chain of failures.
func Deepest(err error) error {
	for {
		next := errors.Unwrap(err)
		if next == nil {
			return err
		}
		err = next
	}
}

// Depth counts how many failures a chain holds.
func Depth(err error) int {
	n := 0
	for err != nil {
		n++
		err = errors.Unwrap(err)
	}
	return n
}

// Tally counts failures by code.
type Tally struct {
	counts map[Code]int
}

// NewTally builds an empty tally.
func NewTally() *Tally {
	return &Tally{counts: map[Code]int{}}
}

// Add records one failure.
func (t *Tally) Add(err error) {
	if err == nil {
		return
	}
	t.counts[CodeOf(err)]++
}

// Count reads back how many failures carried a code.
func (t *Tally) Count(code Code) int {
	return t.counts[code]
}

// Kinds is how many distinct codes the tally holds.
func (t *Tally) Kinds() int {
	return len(t.counts)
}

// Total is how many failures the tally holds.
func (t *Tally) Total() int {
	n := 0
	for _, c := range t.counts {
		n += c
	}
	return n
}

// Lines lists the tally, the most common code first, then by code.
func (t *Tally) Lines() []string {
	kinds := make([]Code, 0, len(t.counts))
	for code := range t.counts {
		kinds = append(kinds, code)
	}
	sort.Slice(kinds, func(i, j int) bool {
		if t.counts[kinds[i]] != t.counts[kinds[j]] {
			return t.counts[kinds[i]] > t.counts[kinds[j]]
		}
		return kinds[i] < kinds[j]
	})
	out := make([]string, 0, len(kinds))
	for _, code := range kinds {
		out = append(out, fmt.Sprintf("%s %d", code, t.counts[code]))
	}
	return out
}

// Gather folds several failures into one, keeping the first code.
func Gather(what string, found []error) error {
	kept := make([]error, 0, len(found))
	for _, err := range found {
		if err != nil {
			kept = append(kept, err)
		}
	}
	if len(kept) == 0 {
		return nil
	}
	if len(kept) == 1 {
		return Wrap(CodeOf(kept[0]), kept[0], "%s", what)
	}
	parts := make([]string, 0, len(kept))
	for _, err := range kept {
		parts = append(parts, err.Error())
	}
	return Wrap(CodeOf(kept[0]), kept[0], "%s (%d failure(s): %s)",
		what, len(kept), strings.Join(parts, "; "))
}
