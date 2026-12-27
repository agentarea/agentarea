package harness

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"syscall"
)

// codexRequirementsFile is where Codex reads the machine's requirements; only they let a person approve a host.
const codexRequirementsFile = "/etc/codex/requirements.toml"

// unsandboxedRefused is why a turn of a client with its sandbox off does not run on a machine that does not allow it.
const unsandboxedRefused = "This machine runs only sandboxed turns, and the client's sandbox is off. " +
	"Turn the client's sandbox on, or start the machine with --allow-unsandboxed (AGENTAREA_DATAPLANE_ALLOW_UNSANDBOXED=true)"

// unjailedRefused is why a turn of a CLI other than Codex does not run on a machine that does not allow it.
const unjailedRefused = "This machine runs only sandboxed turns, and this CLI has no command sandbox: what it runs may do whatever the machine's user may. " +
	"Start the machine with --allow-unsandboxed (AGENTAREA_DATAPLANE_ALLOW_UNSANDBOXED=true) to run it"

// HasJail reports whether a harness kind keeps the commands of a sandboxed turn off the rest of
// the machine. Only Codex does: Claude Code and ACP agents run theirs as the machine's user.
func HasJail(kind string) bool { return kind == kindCodex }

// RunsOnPersonal reports whether a kind without a jail may still run on its owner's own machine:
// Claude Code, in its own command sandbox, which only its owner's approval lets a command leave.
func RunsOnPersonal(kind string) bool { return kind == kindClaude }

// requirementsMissing is why a sandboxed Codex turn cannot run: no approval could reach a host off the list.
const requirementsMissing = codexRequirementsFile + " must turn on Codex's managed network proxy, so a person can allow a host " +
	"the client does not list; run `agentarea dataplane --setup-codex` on the machine, or turn the client's sandbox off"

// maxUploadBytes is the largest task file the machine uploads.
const maxUploadBytes = 50 * 1024 * 1024

// accountFeatures is what a ChatGPT login brings along on its own: the account's apps, plugins, browser and computer use.
func accountFeatures() []string {
	return []string{"apps", "plugins", "remote_plugin", "plugin_discovery_prefetch", "tool_suggest",
		"browser_use", "browser_use_external", "computer_use"}
}

func jsonString(s string) string {
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(s); err != nil {
		return `""`
	}
	return strings.TrimSuffix(b.String(), "\n")
}

// codexConfig is the CLI's config: only the tools the platform gives it, and
// under a sandbox a permission profile that writes the task folder, never
// reads the machine's data and reaches only the allowed domains.
func codexConfig(cfg *Config, home string, clientDomains []string, sandboxed bool) (string, error) {
	lines := []string{"[features]"}
	for _, f := range accountFeatures() {
		lines = append(lines, f+" = false")
	}
	if !sandboxed {
		return strings.Join(append(lines, ""), "\n"), nil
	}
	checked, err := checkedDomains(append(append([]string{}, cfg.AllowDomains...), clientDomains...))
	if err != nil {
		return "", err
	}
	var domains []string
	seen := map[string]bool{}
	for _, d := range checked {
		if !seen[d] {
			seen[d] = true
			domains = append(domains, d)
		}
	}
	hidden := append([]string{cfg.Root}, cfg.Hidden...)
	if cfg.Personal {
		own, err := ownersSecrets()
		if err != nil {
			return "", err
		}
		hidden = append(hidden, own...)
	}
	if cfg.LoginFrom != "" {
		hidden = append(hidden, cfg.LoginFrom)
	}
	absHome, err := filepath.Abs(home)
	if err != nil {
		return "", err
	}
	out := append([]string{fmt.Sprintf("default_permissions = %q", permissionProfile), ""}, lines...)
	if !cfg.Personal {
		out = append(out, "network_proxy = true")
	}
	out = append(out, "",
		"[permissions."+permissionProfile+"]", `extends = ":workspace"`, "",
		"[permissions."+permissionProfile+".filesystem]")
	for _, dir := range hidden {
		abs, err := filepath.Abs(dir)
		if err != nil {
			return "", err
		}
		out = append(out, jsonString(abs)+` = "deny"`)
	}
	// The CLI's sandbox helper and its network proxy's CA live in its home; only
	// a "write" rule reopens a path under a denied one.
	for _, dir := range []string{"tmp", "proxy"} {
		out = append(out, jsonString(filepath.Join(absHome, dir))+` = "write"`)
	}
	if cfg.Personal {
		return strings.Join(append(out, "", "[permissions."+permissionProfile+".network]", "enabled = false", ""), "\n"), nil
	}
	out = append(out, "",
		"[permissions."+permissionProfile+".network]",
		// Every host goes through the proxy: one off the list waits for a person.
		"enabled = true", `mode = "limited"`, "",
		"[permissions."+permissionProfile+".network.domains]")
	for _, d := range domains {
		out = append(out, jsonString(d)+` = "allow"`)
	}
	return strings.Join(append(out, ""), "\n"), nil
}

func unsafeUserChars() *regexp.Regexp { return regexp.MustCompile(`[^a-zA-Z0-9_-]`) }

// profileHome is a person's own CLI home on this machine, so one sender never
// sees another's sessions, and the Codex config written into it.
func profileHome(cfg *Config, kind string, a *turnAssign) (home, config string, err error) {
	safe := unsafeUserChars().ReplaceAllString(a.RequestedBy, "_")
	home = filepath.Join(cfg.Root, "profiles", safe, kind)
	if err := os.MkdirAll(home, 0o700); err != nil {
		return "", "", err
	}
	if kind != kindCodex {
		return home, "", nil
	}
	if cfg.LoginFrom != "" {
		auth := filepath.Join(home, "auth.json")
		if _, err := os.Lstat(auth); errors.Is(err, fs.ErrNotExist) {
			if err := os.Symlink(filepath.Join(cfg.LoginFrom, "auth.json"), auth); err != nil {
				return "", "", err
			}
		} else if err != nil {
			return "", "", err
		}
	}
	config, err = codexConfig(cfg, home, a.AllowDomains, sandboxed(a))
	if err != nil {
		return "", "", err
	}
	if err := os.WriteFile(filepath.Join(home, "config.toml"), []byte(config), 0o600); err != nil {
		return "", "", err
	}
	return home, config, nil
}

// managesNetwork reports whether Codex requirements turn on its managed
// network proxy. Without it Codex blocks a host off the allowlist outright and
// approving the command changes nothing; with it Codex asks for the host and
// the answer reaches it.
func managesNetwork(requirements string) bool {
	enabled := regexp.MustCompile(`^\s*enabled\s*=\s*true\s*$`)
	in := false
	for _, line := range strings.Split(requirements, "\n") {
		trimmed := strings.TrimSpace(line)
		if in {
			if strings.HasPrefix(trimmed, "[") {
				return false
			}
			if enabled.MatchString(line) {
				return true
			}
			continue
		}
		in = trimmed == "[network_proxy]"
	}
	return false
}

func hasNetworkProxyTable(requirements string) bool {
	for _, line := range strings.Split(requirements, "\n") {
		if strings.TrimSpace(line) == "[network_proxy]" {
			return true
		}
	}
	return false
}

func codexRequirements(file string) (string, error) {
	b, err := os.ReadFile(file)
	if errors.Is(err, fs.ErrNotExist) {
		return "", nil
	}
	return string(b), err
}

// SetupCodexRequirements turns on Codex's managed network proxy for this
// machine. The file is the machine's, under /etc, so writing it asks for the
// person's sudo password; written is false when it was on already.
func SetupCodexRequirements() (written bool, err error) {
	current, err := codexRequirements(codexRequirementsFile)
	if err != nil {
		return false, err
	}
	if managesNetwork(current) {
		return false, nil
	}
	if hasNetworkProxyTable(current) {
		return false, fmt.Errorf("%s has a [network_proxy] table without `enabled = true`; set it there", codexRequirementsFile)
	}
	mkdir := asRoot(os.Geteuid(), "mkdir", "-p", filepath.Dir(codexRequirementsFile))
	mkdir.Stdin, mkdir.Stdout, mkdir.Stderr = os.Stdin, os.Stdout, os.Stderr
	if err := mkdir.Run(); err != nil {
		return false, fmt.Errorf("could not write %s: %w", codexRequirementsFile, err)
	}
	sep := ""
	if current != "" && !strings.HasSuffix(current, "\n") {
		sep = "\n"
	}
	tee := asRoot(os.Geteuid(), "tee", "-a", codexRequirementsFile)
	tee.Stdin = strings.NewReader(sep + "\n[network_proxy]\nenabled = true\n")
	tee.Stderr = os.Stderr
	if err := tee.Run(); err != nil {
		return false, fmt.Errorf("could not write %s: %w", codexRequirementsFile, err)
	}
	return true, nil
}

// asRoot runs a command as root: directly when the machine already is, through sudo otherwise.
func asRoot(euid int, name string, args ...string) *exec.Cmd {
	if euid == 0 {
		return exec.Command(name, args...)
	}
	return exec.Command("sudo", append([]string{name}, args...)...)
}

// cliEnv is only what the CLI needs: the machine's own credentials must not reach the commands it runs.
func cliEnv(home string, extra map[string]string) []string {
	env := map[string]string{"HOME": home}
	for k, v := range extra {
		env[k] = v
	}
	for _, name := range []string{"PATH", "LANG", "LC_ALL", "TERM", "TMPDIR", "SSL_CERT_FILE", "SSL_CERT_DIR"} {
		if v, ok := os.LookupEnv(name); ok {
			env[name] = v
		}
	}
	out := make([]string, 0, len(env))
	for k, v := range env {
		out = append(out, k+"="+v)
	}
	return out
}

func taskDir(root, taskID string) (string, error) {
	cwd := filepath.Join(root, "tasks", taskID)
	return cwd, os.MkdirAll(cwd, 0o700)
}

// turnDir is the folder a turn works in, and whether it is the owner's own rather than the task's.
func turnDir(cfg *Config, a *turnAssign) (dir string, own bool, err error) {
	key := deref(a.Folder)
	if key == "" {
		dir, err = taskDir(cfg.Root, a.TaskID)
		return dir, false, err
	}
	if cfg.Folders == "" {
		return "", false, errors.New("this task works in a folder of another machine")
	}
	b, err := os.ReadFile(cfg.Folders)
	if err != nil {
		return "", false, fmt.Errorf("read this machine's folders: %w", withoutPath(err))
	}
	var folders map[string]string
	if err := json.Unmarshal(b, &folders); err != nil {
		return "", false, fmt.Errorf("read this machine's folders: %w", err)
	}
	dir, ok := folders[key]
	if !ok {
		return "", false, errors.New("this machine does not know the folder this task works in; pick it again")
	}
	if !filepath.IsAbs(dir) {
		return "", false, errors.New("the folder this task works in is not given as an absolute path")
	}
	info, err := os.Stat(dir)
	if err != nil {
		return "", false, fmt.Errorf("the folder this task works in: %w", withoutPath(err))
	}
	if !info.IsDir() {
		return "", false, errors.New("where this task works is not a folder")
	}
	return dir, true, nil
}

// withoutPath is why err's path could not be used, without the path: the platform is told the
// error and never the owner's folders.
func withoutPath(err error) error {
	if pe := new(fs.PathError); errors.As(err, &pe) {
		return pe.Err
	}
	return err
}

// privateFile is a file only this user can read; its path goes on a command line instead of its content.
func privateFile(dir, name, content string) (string, error) {
	file := filepath.Join(dir, name)
	if err := os.WriteFile(file, []byte(content), 0o600); err != nil {
		return "", err
	}
	return file, os.Chmod(file, 0o600)
}

// ownersSecrets are the credentials in the owner's home that no turn on their machine needs to
// read: what a turn reads is in the task, for the workspace to see. Only those that exist, as a
// sandbox may refuse to start over a path that does not.
func ownersSecrets() ([]string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return nil, err
	}
	var out []string
	for _, p := range []string{".ssh", ".gnupg", ".aws", ".azure", ".kube", ".config/gcloud", ".config/gh", ".docker/config.json",
		".netrc", ".git-credentials", ".npmrc", ".pypirc", ".claude.json", ".codex/auth.json", ".claude/.credentials.json"} {
		full := filepath.Join(home, p)
		if _, err := os.Stat(full); err == nil {
			out = append(out, full)
		} else if !errors.Is(err, fs.ErrNotExist) {
			return nil, err
		}
	}
	return out, nil
}

// claudeSettings: Claude Code has no command jail here. Its commands wait for
// a person's approval, and its own file tools are kept off the per-person
// profiles and the logins.
func claudeSettings(cfg *Config) (map[string]any, error) {
	root, err := filepath.Abs(cfg.Root)
	if err != nil {
		return nil, err
	}
	secret := []string{filepath.Join(root, "profiles", "**")}
	for _, dir := range cfg.Hidden {
		abs, err := filepath.Abs(dir)
		if err != nil {
			return nil, err
		}
		secret = append(secret, filepath.Join(abs, "**"))
	}
	if cfg.LoginFrom != "" {
		login, err := filepath.Abs(cfg.LoginFrom)
		if err != nil {
			return nil, err
		}
		secret = append(secret, filepath.Join(login, "**"))
	}
	deny := []string{}
	for _, target := range secret {
		deny = append(deny, "Read(/"+target+")", "Edit(/"+target+")")
	}
	settings := map[string]any{"permissions": map[string]any{"deny": deny}}
	if cfg.Personal {
		hidden := []string{root}
		for _, dir := range cfg.Hidden {
			abs, err := filepath.Abs(dir)
			if err != nil {
				return nil, err
			}
			hidden = append(hidden, abs)
		}
		own, err := ownersSecrets()
		if err != nil {
			return nil, err
		}
		if cfg.LoginFrom != "" {
			login, err := filepath.Abs(cfg.LoginFrom)
			if err != nil {
				return nil, err
			}
			own = append(own, login)
		}
		hidden = append(hidden, own...)
		// The sandbox holds commands; Claude's own file tools go by these rules.
		for _, p := range hidden[1:] {
			deny = append(deny, "Read(/"+p+")", "Edit(/"+p+")", "Read(/"+p+"/**)", "Edit(/"+p+"/**)")
		}
		settings["permissions"] = map[string]any{"deny": deny}
		settings["sandbox"] = map[string]any{"enabled": true, "failIfUnavailable": true, "autoAllowBashIfSandboxed": true,
			"filesystem": map[string]any{"denyRead": hidden, "denyWrite": hidden, "allowRead": []string{filepath.Join(root, "tasks")},
				"allowWrite": []string{}}}
	}
	return settings, nil
}

// apiRoute is a path on the platform's API; it refuses one that would leave its origin.
func apiRoute(api *url.URL, pathname string) (string, error) {
	ref, err := url.Parse(strings.TrimSuffix(api.Path, "/") + pathname)
	if err != nil {
		return "", err
	}
	u := api.ResolveReference(ref)
	if u.Scheme != api.Scheme || u.Host != api.Host {
		return "", fmt.Errorf("%s leaves the platform's API", logged(pathname))
	}
	return u.String(), nil
}

// taskFiles are the task folder's files, without the folders a CLI fills with tooling rather than results.
func taskFiles(dir, base string) ([]string, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	var files []string
	for _, e := range entries {
		name := e.Name()
		if strings.HasPrefix(name, ".") || name == "node_modules" || name == "__pycache__" {
			continue
		}
		rel := name
		if base != "" {
			rel = base + "/" + name
		}
		switch {
		case e.IsDir():
			sub, err := taskFiles(filepath.Join(dir, name), rel)
			if err != nil {
				return nil, err
			}
			files = append(files, sub...)
		case e.Type().IsRegular():
			files = append(files, rel)
		}
	}
	return files, nil
}

// readTaskFile reads one listed file of the task folder. The turn may have left something running
// that swaps it for a link or a pipe since it was listed, and this process is not sandboxed: the
// opened file is what is checked, and a link out of the folder does not open.
func readTaskFile(root *os.Root, rel string) (data []byte, err error) {
	f, err := root.OpenFile(filepath.FromSlash(rel), os.O_RDONLY|syscall.O_NONBLOCK, 0)
	if err != nil {
		return nil, err
	}
	defer func() { err = errors.Join(err, f.Close()) }()
	info, err := f.Stat()
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, errors.New("not a regular file")
	}
	data, err = io.ReadAll(io.LimitReader(f, maxUploadBytes+1))
	if err == nil && len(data) > maxUploadBytes {
		return nil, fmt.Errorf("larger than %d bytes", maxUploadBytes)
	}
	return data, err
}

// uploadTaskFiles copies the task folder up, so the platform opens what the CLI made.
func uploadTaskFiles(ctx context.Context, client *http.Client, api *url.URL, key, taskID, cwd string, log *slog.Logger) error {
	files, err := taskFiles(cwd, "")
	if err != nil {
		return err
	}
	root, err := os.OpenRoot(cwd)
	if err != nil {
		return err
	}
	defer func() { _ = root.Close() }()
	for _, rel := range files {
		data, err := readTaskFile(root, rel)
		if err != nil {
			log.Warn("A task file was not uploaded", "file", rel, "error", err.Error())
			continue
		}
		segments := strings.Split(rel, "/")
		for i, s := range segments {
			segments[i] = url.PathEscape(s)
		}
		route, err := apiRoute(api, "/v1/runner/tasks/"+url.PathEscape(taskID)+"/files/"+strings.Join(segments, "/"))
		if err != nil {
			return err
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodPut, route, bytes.NewReader(data))
		if err != nil {
			return err
		}
		req.Header.Set("Authorization", "Bearer "+key)
		req.Header.Set("Content-Type", "application/octet-stream")
		res, err := client.Do(req)
		if err != nil {
			return err
		}
		answer, readErr := io.ReadAll(res.Body)
		if err := res.Body.Close(); err != nil {
			log.Warn("Closing an upload's answer failed", "file", rel, "error", err.Error())
		}
		if res.StatusCode < 200 || res.StatusCode > 299 {
			log.Error("The platform refused a task file", "file", rel, "status", res.StatusCode, "answer", logged(string(answer)))
		} else if readErr != nil {
			log.Warn("Reading an upload's answer failed", "file", rel, "error", readErr.Error())
		}
	}
	return nil
}

// runnerReport is the models a harness offers, as `hello` reports them.
type runnerReport struct {
	Models       []reportedModel `json:"models"`
	DefaultModel *string         `json:"default_model"`
}

type reportedModel struct {
	Name             string   `json:"name"`
	ReasoningLevels  []string `json:"reasoning_levels"`
	DefaultReasoning *string  `json:"default_reasoning"`
}

// codexRunnerReport is the models the signed-in CLI offers, from Codex's own model cache in its login home.
func codexRunnerReport(loginFrom string) (*runnerReport, error) {
	if loginFrom == "" {
		return nil, nil
	}
	b, err := os.ReadFile(filepath.Join(loginFrom, "models_cache.json"))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var parsed any
	if err := json.Unmarshal(b, &parsed); err != nil {
		return nil, fmt.Errorf("models_cache.json: %w", err)
	}
	raw, ok := parsed.([]any)
	if !ok {
		raw = list(obj(parsed)["models"])
	}
	report := &runnerReport{Models: []reportedModel{}}
	for _, m := range raw {
		model := obj(m)
		slug, ok := model["slug"].(string)
		if model["visibility"] != "list" || !ok {
			continue
		}
		levels := []string{}
		for _, l := range list(model["supported_reasoning_levels"]) {
			if effort, ok := obj(l)["effort"].(string); ok {
				levels = append(levels, effort)
			}
		}
		var def *string
		if d, ok := model["default_reasoning_level"].(string); ok {
			def = &d
		}
		report.Models = append(report.Models, reportedModel{Name: slug, ReasoningLevels: levels, DefaultReasoning: def})
	}
	if len(report.Models) > 0 {
		report.DefaultModel = &report.Models[0].Name
	}
	return report, nil
}
