// Package code runs a script an agent wrote that calls the agent's tools. The script
// runs in QuickJS compiled to WebAssembly: it has no network, no files, no environment
// and no secrets, and it calls nothing itself. A round answers with the tool calls the
// script made that have no answer yet; the run makes each of them the way it makes any
// tool call (policy, approval, budget, log) and starts the script over with the answers.
package code

import (
	"bytes"
	"context"
	_ "embed" // the engine and the prelude
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"
	"sync"
	"testing/fstest"
	"time"

	"github.com/tetratelabs/wazero"
	"github.com/tetratelabs/wazero/imports/wasi_snapshot_preview1"
	"github.com/tetratelabs/wazero/sys"
)

// quickjsWASM is qjs-wasi.wasm of quickjs-ng v0.18.0 (MIT), sha256
// 2c218412cb8b17e46ee91bea7556ec38f5b9b6bd6312fddd3ceeed14aa71eaaa.
//
//go:embed quickjs.wasm
var quickjsWASM []byte

//go:embed prelude.js
var preludeJS []byte

//go:embed compile.js
var compileJS []byte

// sucraseJS is sucrase 3.35.1 (MIT) bundled into one module that sets __strip:
//
//	import { transform } from "sucrase";
//	globalThis.__strip = (s) => transform(s, { transforms: ["typescript"], disableESTransforms: true, keepUnusedImports: true }).code;
//
// esbuild in.js --bundle --minify --format=esm --target=es2023
//
//go:embed sucrase.js
var sucraseJS []byte

// Limits of one round.
const (
	MaxSourceBytes = 64 * 1024
	memoryPages    = 128 * 16 // 128 MiB of 64 KiB pages
	roundTimeout   = 10 * time.Second
	maxReplyBytes  = 16 << 20
	maxLogChars    = 4000
	maxErrorChars  = 4000
	maxDescribed   = 20
	// MaxArgsChars bounds one call's arguments, which the run's history carries.
	MaxArgsChars = 256 * 1024
)

// Method is one tool as the script sees it: Tool is the run's name of it, Type its
// TypeScript declaration.
type Method struct {
	Tool string `json:"tool"`
	Type string `json:"type"`
}

// API is the script's tools object: methods by name, by namespace.
type API map[string]map[string]Method

// Script is compiled source, ready to run.
type Script struct {
	JS  string `json:"js"`
	API API    `json:"api"`
	// Now is the only time the script sees, in Unix milliseconds.
	Now int64 `json:"now"`
}

// Answer is what a call gave the script: Value, or the error its promise rejects with.
type Answer struct {
	Tool  string          `json:"tool"`
	Value json.RawMessage `json:"value,omitempty"`
	Error *string         `json:"error,omitempty"`
}

// Call is a tool call the script waits for; N is its number in the script, from 0.
type Call struct {
	N    int            `json:"n"`
	Tool string         `json:"tool"`
	Args map[string]any `json:"args"`
}

// Outcome is how a round ended: with calls to make, or with the script's end. Error is
// for the script's author.
type Outcome struct {
	Pending []Call
	// Value is the JSON the script returned, empty when it returned nothing.
	Value string
	Error string
	Logs  []string
}

// SourceError is source that does not compile; it is the author's to fix.
type SourceError struct{ Msg string }

func (e *SourceError) Error() string { return e.Msg }

// ErrDiverged is a script that did not repeat the calls it made before.
var ErrDiverged = errors.New("the script did not repeat its earlier calls")

// Engine runs scripts; it compiles QuickJS on first use and is safe for concurrent use.
type Engine struct {
	// slots bounds the rounds that run at once, and so their memory.
	slots chan struct{}

	once    sync.Once
	err     error
	runtime wazero.Runtime
	module  wazero.CompiledModule
}

// NewEngine builds an engine that runs at most parallel rounds at once.
func NewEngine(parallel int) *Engine { return &Engine{slots: make(chan struct{}, parallel)} }

func (e *Engine) start() error {
	e.once.Do(func() {
		ctx := context.Background()
		e.runtime = wazero.NewRuntimeWithConfig(ctx, wazero.NewRuntimeConfig().
			WithMemoryLimitPages(memoryPages).WithCloseOnContextDone(true))
		if _, err := wasi_snapshot_preview1.Instantiate(ctx, e.runtime); err != nil {
			e.err = fmt.Errorf("start the script engine: %w", err)
			return
		}
		if e.module, e.err = e.runtime.CompileModule(ctx, quickjsWASM); e.err != nil {
			e.err = fmt.Errorf("compile the script engine: %w", e.err)
		}
	})
	return e.err
}

// Compile turns the body of an async TypeScript function into JavaScript. Types are
// removed, not checked. The compiler runs in the engine, under a script's limits.
func (e *Engine) Compile(ctx context.Context, source string) (string, error) {
	if strings.TrimSpace(source) == "" {
		return "", &SourceError{Msg: "code must be a non-empty string"}
	}
	if len(source) > MaxSourceBytes {
		return "", &SourceError{Msg: fmt.Sprintf("code is %d bytes, more than the %d allowed", len(source), MaxSourceBytes)}
	}
	var r struct{ JS, Error string }
	failure, err := e.evaluate(ctx, "compile.js", &r, func(context.Context) (fstest.MapFS, error) {
		return fstest.MapFS{"compile.js": {Data: compileJS}, "sucrase.js": {Data: sucraseJS},
			"main.ts": {Data: []byte("export default async function script() {\n" + source + "\n}\n")}}, nil
	})
	switch {
	case err != nil:
		return "", err
	case failure != "":
		return "", &SourceError{Msg: "the code cannot be compiled: " + failure}
	case r.Error != "":
		return "", &SourceError{Msg: "the code does not parse: " + r.Error}
	}
	return r.JS, nil
}

// Run runs one round of s over the answers its first settled calls got, which answers
// reads once the round has its slot. An error is the platform's; what the script did
// wrong is Outcome.Error.
func (e *Engine) Run(ctx context.Context, s Script, settled int, answers func(ctx context.Context) ([]Answer, error)) (Outcome, error) {
	if s.API == nil {
		s.API = API{}
	}
	var r struct {
		Pending                []Call
		Value, Error, Diverged string
		Logs                   []string
	}
	failure, err := e.evaluate(ctx, "prelude.js", &r, func(ctx context.Context) (fstest.MapFS, error) {
		given := []Answer{}
		if settled > 0 {
			var err error
			if given, err = answers(ctx); err != nil {
				return nil, err
			}
		}
		job, err := json.Marshal(map[string]any{
			"now": s.Now, "api": s.API, "answers": given,
			"maxLog": maxLogChars, "maxDescribed": maxDescribed, "maxError": maxErrorChars, "maxArgs": MaxArgsChars,
		})
		if err != nil {
			return nil, fmt.Errorf("encode the script's job: %w", err)
		}
		return fstest.MapFS{"job.json": {Data: job}, "main.js": {Data: []byte(s.JS)}, "prelude.js": {Data: preludeJS}}, nil
	})
	switch {
	case err != nil:
		return Outcome{}, err
	case failure != "":
		return Outcome{Error: failure}, nil
	case r.Diverged != "":
		return Outcome{}, fmt.Errorf("%w: %s", ErrDiverged, r.Diverged)
	}
	// The script can print a reply of its own. Its calls are decided like any others, but
	// their numbers name them in the ledger, so they must be the next ones.
	for i, c := range r.Pending {
		if c.N != settled+i {
			return Outcome{Error: forgedReply}, nil
		}
	}
	return Outcome{Pending: r.Pending, Value: r.Value, Error: clip(r.Error, 2*maxErrorChars), Logs: r.Logs}, nil
}

const forgedReply = "the code wrote to the engine's own output"

func clip(s string, limit int) string {
	if r := []rune(s); len(r) > limit {
		return string(r[:limit]) + "... [cut]"
	}
	return s
}

// evaluate runs a module of the files in the engine and reads its one JSON reply into
// out. failure is what the code in the engine did wrong.
func (e *Engine) evaluate(ctx context.Context, module string, out any, files func(ctx context.Context) (fstest.MapFS, error)) (failure string, err error) {
	if err := e.start(); err != nil {
		return "", err
	}
	select {
	case e.slots <- struct{}{}:
		defer func() { <-e.slots }()
	case <-ctx.Done():
		return "", ctx.Err()
	}
	in, err := files(ctx)
	if err != nil {
		return "", err
	}
	stdout, stderr := &limited{max: maxReplyBytes}, &limited{max: 4096}
	round, cancel := context.WithTimeout(ctx, roundTimeout)
	defer cancel()
	mod, err := e.runtime.InstantiateModule(round, e.module, wazero.NewModuleConfig().WithName("").
		WithArgs("qjs", "-m", "/in/"+module).WithStdout(stdout).WithStderr(stderr).
		WithFSConfig(wazero.NewFSConfig().WithFSMount(in, "/in")).WithSysNanotime().WithSysWalltime())
	if mod != nil {
		defer func() { _ = mod.Close(context.WithoutCancel(ctx)) }()
	}
	var exit *sys.ExitError
	switch {
	case ctx.Err() != nil:
		return "", ctx.Err()
	case round.Err() != nil:
		return fmt.Sprintf("the code computed for more than %s between tool calls and was stopped", roundTimeout), nil
	case err != nil && !errors.As(err, &exit):
		return "", fmt.Errorf("run the script engine: %w", err)
	case stdout.cut:
		return fmt.Sprintf("the result is larger than %d MiB", maxReplyBytes>>20), nil
	case strings.Contains(stderr.String(), "out of memory"):
		return "the code ran out of memory", nil
	case stdout.Len() == 0:
		return "the code stopped on an error nothing caught: " + clip(strings.TrimSpace(stderr.String()), 1000), nil
	}
	if err := json.Unmarshal(stdout.Bytes(), out); err != nil {
		return forgedReply, nil //nolint:nilerr // only the code in the engine can have written it
	}
	return "", nil
}

// limited keeps the first max bytes written to it.
type limited struct {
	bytes.Buffer
	max int
	cut bool
}

var _ io.Writer = (*limited)(nil)

func (l *limited) Write(p []byte) (int, error) {
	if room := l.max - l.Len(); len(p) > room {
		l.cut = true
		_, _ = l.Buffer.Write(p[:max(room, 0)])
		return len(p), nil
	}
	return l.Buffer.Write(p)
}
