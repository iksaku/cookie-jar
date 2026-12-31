// Package ssr runs the trusted Vue bundle in embedded V8, without host I/O.
package ssr

import (
	"context"
	"encoding/json"
	"errors"
	"sync"
	"time"

	v8 "github.com/tommie/v8go"
)

type Rendered struct {
	Head []string `json:"head"`
	Body string   `json:"body"`
}

type job struct {
	ctx   context.Context
	page  []byte
	reply chan result
}
type result struct {
	output *Rendered
	err    error
}

type Renderer struct {
	bundle string
	jobs   chan job
	stop   chan struct{}
	done   chan struct{}
	once   sync.Once
}

func New(bundle string) *Renderer {
	r := &Renderer{bundle: bundle, jobs: make(chan job, 8), stop: make(chan struct{}), done: make(chan struct{})}
	go r.work()
	return r
}

func (r *Renderer) Close() { r.once.Do(func() { close(r.stop) }); <-r.done }

func (r *Renderer) Render(ctx context.Context, page []byte) (*Rendered, error) {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	j := job{ctx: ctx, page: append([]byte(nil), page...), reply: make(chan result, 1)}
	select {
	case <-r.stop:
		return nil, errors.New("SSR closed")
	default:
	}
	select {
	case r.jobs <- j:
	default:
		return nil, errors.New("SSR queue full")
	}
	select {
	case out := <-j.reply:
		return out.output, out.err
	case <-ctx.Done():
		return nil, ctx.Err()
	case <-r.stop:
		return nil, errors.New("SSR closed")
	}
}

func (r *Renderer) work() {
	defer close(r.done)
	for {
		select {
		case <-r.stop:
			return
		case j := <-r.jobs:
			if j.ctx.Err() != nil {
				continue
			}
			out, err := r.render(j.ctx, j.page)
			j.reply <- result{out, err}
		}
	}
}

func (r *Renderer) render(ctx context.Context, page []byte) (*Rendered, error) {
	if !json.Valid(page) {
		return nil, errors.New("invalid SSR page")
	}
	iso := v8.NewIsolate()
	defer iso.Dispose()
	vm := v8.NewContext(iso)
	defer vm.Close()
	finished, watched := make(chan struct{}), make(chan struct{})
	go func() {
		defer close(watched)
		select {
		case <-ctx.Done():
			iso.TerminateExecution()
		case <-finished:
		}
	}()
	// Join the watchdog before releasing its isolate, including on JS errors.
	defer func() { close(finished); <-watched }()
	if _, err := vm.RunScript(r.bundle, "renderer.js"); err != nil {
		return nil, err
	}
	value, err := vm.RunScript("renderPage("+string(page)+").then(JSON.stringify)", "render.js")
	if err != nil {
		return nil, err
	}
	promise, err := value.AsPromise()
	if err != nil {
		return nil, err
	}
	vm.PerformMicrotaskCheckpoint()
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	if promise.State() != v8.Fulfilled {
		return nil, errors.New("SSR promise did not fulfill")
	}
	var output Rendered
	if err := json.Unmarshal([]byte(promise.Result().String()), &output); err != nil {
		return nil, err
	}
	return &output, nil
}
