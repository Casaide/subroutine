package trace

import "context"

type recorderKey struct{}
type causeKey struct{}

// WithRecorder returns a context whose code records events to r. A program that
// finds a recorder records what it does; with none it records nothing.
func WithRecorder(ctx context.Context, r *Recorder) context.Context {
	return context.WithValue(ctx, recorderKey{}, r)
}

// RecorderFrom returns the context's recorder, or nil.
func RecorderFrom(ctx context.Context) *Recorder {
	r, _ := ctx.Value(recorderKey{}).(*Recorder)
	return r
}

// WithCause returns a context that names ref as the cause of what happens next:
// a program passes the event for the call it is about to make, and whatever
// answers the call records that it happened because of it.
func WithCause(ctx context.Context, ref Ref) context.Context {
	return context.WithValue(ctx, causeKey{}, ref)
}

// CauseFrom returns the context's cause, if it has one.
func CauseFrom(ctx context.Context) (Ref, bool) {
	r, ok := ctx.Value(causeKey{}).(Ref)
	return r, ok
}
