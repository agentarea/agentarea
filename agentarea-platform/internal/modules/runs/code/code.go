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

	"github.com/evanw/esbuild/pkg/api"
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

// Limits of one round.
const (
	MaxSourceBytes = 64 * 1024
	memoryPages    = 128 * 16 // 128 MiB of 64 KiB pages
	roundTimeout   = 10 * time.Second
	maxReplyBytes  = 32 << 20
	maxLogChars    = 4000
	maxDescribed   = 20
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

// Compile turns the body of an async TypeScript function into JavaScript. Types are
// removed, not checked.
func Compile(source string) (string, error) {
	if strings.TrimSpace(source) == "" {
		return "", &SourceError{Msg: "code must be a non-empty string"}
	}
	if len(source) > MaxSourceBytes {
		return "", &SourceError{Msg: fmt.Sprintf("code is %d bytes, more than the %d allowed", len(source), MaxSourceBytes)}
	}
	res := api.Transform("export default async function script() {\n"+source+"\n}\n", api.TransformOptions{
		Loader: api.LoaderTS, Target: api.ES2023, Charset: api.CharsetUTF8, LogLevel: api.LogLevelSilent,
	})
	if len(res.Errors) == 0 {
		return string(res.Code), nil
	}
	m := res.Errors[0]
	msg := "the code does not parse: " + m.Text
	if m.Location != nil {
		msg += fmt.Sprintf(" (line %d: %s)", m.Location.Line-1, strings.TrimSpace(m.Location.LineText))
	}
	return "", &SourceError{Msg: msg}
}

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

// Run runs one round of s over the answers its first calls got. An error is the
// platform's; what the script did wrong is Outcome.Error.
func (e *Engine) Run(ctx context.Context, s Script, answers []Answer) (Outcome, error) {
	if err := e.start(); err != nil {
		return Outcome{}, err
	}
	if answers == nil {
		answers = []Answer{}
	}
	if s.API == nil {
		s.API = API{}
	}
	job, err := json.Marshal(map[string]any{
		"now": s.Now, "api": s.API, "answers": answers, "maxLog": maxLogChars, "maxDescribed": maxDescribed,
	})
	if err != nil {
		return Outcome{}, fmt.Errorf("encode the script's job: %w", err)
	}
	select {
	case e.slots <- struct{}{}:
		defer func() { <-e.slots }()
	case <-ctx.Done():
		return Outcome{}, ctx.Err()
	}
	files := fstest.MapFS{"job.json": {Data: job}, "main.js": {Data: []byte(s.JS)}, "prelude.js": {Data: preludeJS}}
	stdout, stderr := &limited{max: maxReplyBytes}, &limited{max: 4096}
	round, cancel := context.WithTimeout(ctx, roundTimeout)
	defer cancel()
	mod, err := e.runtime.InstantiateModule(round, e.module, wazero.NewModuleConfig().WithName("").
		WithArgs("qjs", "-m", "/in/prelude.js").WithStdout(stdout).WithStderr(stderr).
		WithFSConfig(wazero.NewFSConfig().WithFSMount(files, "/in")).WithSysNanotime().WithSysWalltime())
	if mod != nil {
		defer func() { _ = mod.Close(context.WithoutCancel(ctx)) }()
	}
	return outcome(ctx, round, err, stdout, stderr)
}

func outcome(ctx, round context.Context, err error, stdout, stderr *limited) (Outcome, error) {
	var exit *sys.ExitError
	exited := err == nil || errors.As(err, &exit)
	switch {
	case ctx.Err() != nil:
		return Outcome{}, ctx.Err()
	case round.Err() != nil:
		return Outcome{Error: fmt.Sprintf("the code computed for more than %s between tool calls and was stopped", roundTimeout)}, nil
	case !exited:
		return Outcome{}, fmt.Errorf("run the script engine: %w", err)
	case stdout.cut:
		return Outcome{Error: fmt.Sprintf("the result is larger than %d MiB", maxReplyBytes>>20)}, nil
	case stdout.Len() == 0 && strings.Contains(stderr.String(), "out of memory"):
		return Outcome{Error: "the code ran out of memory"}, nil
	case stdout.Len() == 0:
		return Outcome{}, fmt.Errorf("the script engine gave no reply: %s", stderr.String())
	}
	var r struct {
		Pending  []Call   `json:"pending"`
		Value    string   `json:"value"`
		Error    string   `json:"error"`
		Diverged string   `json:"diverged"`
		Logs     []string `json:"logs"`
	}
	if err := json.Unmarshal(stdout.Bytes(), &r); err != nil {
		return Outcome{Error: "the code wrote to the engine's own output"}, nil //nolint:nilerr // only the script can have
	}
	if r.Diverged != "" {
		return Outcome{}, fmt.Errorf("%w: %s", ErrDiverged, r.Diverged)
	}
	return Outcome{Pending: r.Pending, Value: r.Value, Error: r.Error, Logs: r.Logs}, nil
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
