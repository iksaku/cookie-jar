package ssr_test

import (
	"context"
	"encoding/json"
	"fmt"
	"sync"
	"testing"
	"time"

	"app/internal/ssr"
)

func TestDeadlineFailureRecoveryAndIsolation(t *testing.T) {
	r := ssr.New(`globalThis.renderPage = async page => {
		if(page.loop) while(true) {}
		if(page.pending) return new Promise(()=>{});
		if(page.node) return require('node:fs');
		globalThis.previous ??= page.name;
		return {head:[],body:globalThis.previous};
	};`)
	defer r.Close()
	for _, page := range []string{`{"loop":true}`, `{"pending":true}`, `{"node":true}`} {
		ctx, cancel := context.WithTimeout(context.Background(), 150*time.Millisecond)
		start := time.Now()
		_, err := r.Render(ctx, []byte(page))
		cancel()
		if err == nil || time.Since(start) > time.Second {
			t.Fatalf("failure was not bounded: %v", err)
		}
		out, err := r.Render(context.Background(), []byte(`{"name":"recovered"}`))
		if err != nil || out.Body != "recovered" {
			t.Fatalf("recovery: %+v %v", out, err)
		}
	}
	var wg sync.WaitGroup
	for i := range 6 {
		wg.Go(func() {
			name := fmt.Sprintf("private-%d", i)
			page, _ := json.Marshal(map[string]string{"name": name})
			out, err := r.Render(context.Background(), page)
			if err != nil || out.Body != name {
				t.Errorf("isolation for %s: %+v %v", name, out, err)
			}
		})
	}
	wg.Wait()
}
