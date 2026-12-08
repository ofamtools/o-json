package workspace

import (
	"context"
	"errors"
	"sync"

	"ofam.dev/o-json/ext/browser"
	"ofam.dev/o-json/ext/clipboard"
	"ofam.dev/o-json/ext/terminal"
	"ofam.dev/o-json/subsystems/values"
)

var errUnregistered = errors.New("default workspace is not registered")

type engine struct {
	mu      sync.Mutex
	session *Session
	copy    func(context.Context, string) error
}

func newEngine(deps Dependencies) *engine {
	return &engine{session: NewSession(deps.Session), copy: deps.Copy}
}

func (e *engine) Start(ctx context.Context, launch Launch) error {
	if e.session == nil {
		return errUnregistered
	}
	switch {
	case launch.Model != nil:
		return terminal.Run(ctx, launch.Model)
	case launch.URL != "":
		return browser.Open(ctx, launch.URL)
	case launch.Capture != nil:
		return terminal.RenderTutorial(ctx, terminal.Capture(*launch.Capture))
	default:
		return errors.New("workspace launch requires a terminal model, URL or tutorial capture")
	}
}

func (e *engine) Dispatch(ctx context.Context, input Input) (values.Snapshot, error) {
	if e.session == nil {
		return values.Snapshot{}, errUnregistered
	}
	e.mu.Lock()
	snapshot, err := e.session.Apply(input)
	e.mu.Unlock()
	if err != nil {
		return snapshot, err
	}
	if input.CheckBrowser {
		return snapshot.WithTransport(values.NewTransportResult("", browser.Available())), nil
	}
	return e.clipboard(ctx, input.Clipboard, snapshot)
}

func (e *engine) Snapshot() values.Snapshot {
	if e.session == nil {
		return values.Snapshot{}
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.session.Snapshot()
}

func (e *engine) clipboard(ctx context.Context, op Clipboard, snapshot values.Snapshot) (values.Snapshot, error) {
	switch op.Action {
	case ClipboardRead:
		text, err := clipboard.Read(ctx)
		return snapshot.WithTransport(values.NewTransportResult(text, err == nil)), err
	case ClipboardWrite:
		if e.copy != nil {
			return snapshot, e.copy(ctx, op.Text)
		}
		return snapshot, clipboard.Write(ctx, op.Text)
	case ClipboardCanRead:
		return snapshot.WithTransport(values.NewTransportResult("", clipboard.CanRead())), nil
	case ClipboardCanCopy:
		return snapshot.WithTransport(values.NewTransportResult("", e.copy != nil || clipboard.CanWrite())), nil

	}
	return snapshot, nil
}
