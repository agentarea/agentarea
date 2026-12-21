package harness

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"os"
	"os/exec"
	"sync"
	"syscall"
)

// proc is a CLI the machine started, its stdio piped.
type proc struct {
	name   string
	cmd    *exec.Cmd
	stdin  io.WriteCloser
	stdout io.ReadCloser
	stderr *tail
	exited chan struct{}
	state  *os.ProcessState
}

func startProc(name string, command []string, dir string, env []string) (*proc, error) {
	cmd := exec.Command(command[0], command[1:]...) //nolint:gosec // the harness's own command
	cmd.Dir = dir
	cmd.Env = env
	cmd.WaitDelay = cancelGrace
	p := &proc{name: name, cmd: cmd, stderr: &tail{}, exited: make(chan struct{})}
	cmd.Stderr = p.stderr
	var err error
	if p.stdin, err = cmd.StdinPipe(); err != nil {
		return nil, err
	}
	if p.stdout, err = cmd.StdoutPipe(); err != nil {
		return nil, err
	}
	if err := cmd.Start(); err != nil {
		return nil, errors.New(spawnFailure(name, err))
	}
	return p, nil
}

// serve hands each line the CLI writes to onLine, then waits for it to exit.
func (p *proc) serve(log *slog.Logger, onLine func([]byte)) {
	if err := readLines(p.stdout, onLine); err != nil {
		log.Warn("Reading the CLI's output failed", "cli", p.name, "error", err.Error())
	}
	err := p.cmd.Wait()
	var exit *exec.ExitError
	if err != nil && !errors.As(err, &exit) {
		log.Warn("Waiting for the CLI failed", "cli", p.name, "error", err.Error())
	}
	p.state = p.cmd.ProcessState
	close(p.exited)
}

func (p *proc) running() bool {
	select {
	case <-p.exited:
		return false
	default:
		return true
	}
}

// exitError is why the CLI ended, as a turn's error says it.
func (p *proc) exitError() string {
	if s := p.stderr.String(); s != "" {
		return s
	}
	code := "unknown"
	if p.state != nil {
		code = p.state.String()
		if c := p.state.ExitCode(); c >= 0 {
			code = fmt.Sprint(c)
		}
	}
	return fmt.Sprintf("%s exited with %s", p.name, code)
}

func (p *proc) signal(log *slog.Logger, sig os.Signal) {
	if !p.running() {
		return
	}
	if err := p.cmd.Process.Signal(sig); err != nil && !errors.Is(err, os.ErrProcessDone) {
		log.Warn("Could not signal the CLI", "cli", p.name, "signal", sig.String(), "error", err.Error())
	}
}

func (p *proc) terminate(log *slog.Logger) { p.signal(log, syscall.SIGTERM) }

func (p *proc) kill(log *slog.Logger) { p.signal(log, syscall.SIGKILL) }

// spawnFailure is why a CLI could not start, as a turn's error says it.
func spawnFailure(name string, err error) string {
	if errors.Is(err, exec.ErrNotFound) || errors.Is(err, fs.ErrNotExist) {
		return name + " not found on PATH"
	}
	return fmt.Sprintf("%s could not start: %v", name, err)
}

// readLines hands each newline-delimited line of r to fn, the last one even without its newline.
func readLines(r io.Reader, fn func([]byte)) error {
	br := bufio.NewReader(r)
	for {
		line, err := br.ReadBytes('\n')
		if line = bytes.TrimRight(line, "\r\n"); len(line) > 0 {
			fn(line)
		}
		if errors.Is(err, io.EOF) || errors.Is(err, os.ErrClosed) {
			return nil
		}
		if err != nil {
			return err
		}
	}
}

// tail keeps the last stderrTail bytes a CLI wrote to stderr.
type tail struct {
	mu  sync.Mutex
	buf []byte
}

func (t *tail) Write(b []byte) (int, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.buf = append(t.buf, b...)
	if len(t.buf) > stderrTail {
		t.buf = append([]byte(nil), t.buf[len(t.buf)-stderrTail:]...)
	}
	return len(b), nil
}

func (t *tail) String() string {
	t.mu.Lock()
	defer t.mu.Unlock()
	return string(bytes.TrimSpace(t.buf))
}
