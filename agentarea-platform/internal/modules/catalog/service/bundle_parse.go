package service

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"regexp"
	"strconv"
	"strings"

	"go.yaml.in/yaml/v3"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/httpx"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/httpx/wirejson"
)

// BundleParseError is source text or a folder that is not a valid bundle.
type BundleParseError struct{ Msg string }

func (e *BundleParseError) Error() string { return e.Msg }

const (
	// BundleMaxBytes caps a bundle's source text and an agent folder.
	BundleMaxBytes  = 5 * 1024 * 1024
	bundleMaxNodes  = 200_000
	yamlMaxDepth    = 64
	folderYAMLBytes = 1024 * 1024
	// RootAgentKey is the key of the agent an agent folder declares.
	RootAgentKey = "agent"
)

var (
	frontmatterRe = regexp.MustCompile(`(?s)\A---\r?\n(?:---|(.*?)\r?\n---)\r?\n?(.*)\z`)
	driveLetterRe = regexp.MustCompile(`^[A-Za-z]:`)
)

// untrustedYAMLError is UntrustedYamlError and the YAML errors under it.
type untrustedYAMLError struct{ msg string }

func (e *untrustedYAMLError) Error() string { return e.msg }

// loadUntrustedYAML is load_untrusted_yaml: one document, no aliases or merge
// keys, at most maxNodes nodes and yamlMaxDepth levels; mappings keep their order.
func loadUntrustedYAML(text string, maxNodes, maxBytes int) (any, error) {
	if len(text) > maxBytes {
		return nil, &untrustedYAMLError{fmt.Sprintf("YAML is larger than %d bytes", maxBytes)}
	}
	dec := yaml.NewDecoder(bytes.NewReader([]byte(text)))
	var doc yaml.Node
	if err := dec.Decode(&doc); err != nil {
		if errors.Is(err, io.EOF) {
			return nil, nil
		}
		return nil, &untrustedYAMLError{err.Error()}
	}
	var more yaml.Node
	if err := dec.Decode(&more); !errors.Is(err, io.EOF) {
		return nil, &untrustedYAMLError{"expected a single document in the stream"}
	}
	if len(doc.Content) == 0 {
		return nil, nil
	}
	l := yamlLoad{max: maxNodes}
	return l.value(doc.Content[0], 1)
}

type yamlLoad struct{ nodes, max int }

func (l *yamlLoad) value(n *yaml.Node, depth int) (any, error) {
	if n.Kind == yaml.AliasNode {
		return nil, &untrustedYAMLError{"YAML aliases are not accepted here"}
	}
	l.nodes++
	if l.nodes > l.max {
		return nil, &untrustedYAMLError{fmt.Sprintf("YAML holds at most %d nodes here", l.max)}
	}
	if depth > yamlMaxDepth {
		return nil, &untrustedYAMLError{fmt.Sprintf("YAML is nested deeper than %d levels", yamlMaxDepth)}
	}
	switch n.Kind {
	case yaml.SequenceNode:
		out := make([]any, 0, len(n.Content))
		for _, c := range n.Content {
			v, err := l.value(c, depth+1)
			if err != nil {
				return nil, err
			}
			out = append(out, v)
		}
		return out, nil
	case yaml.MappingNode:
		for i := 0; i+1 < len(n.Content); i += 2 {
			if n.Content[i].ShortTag() == "!!merge" {
				return nil, &untrustedYAMLError{"YAML merge keys are not accepted here"}
			}
		}
		out := wirejson.Object{}
		for i := 0; i+1 < len(n.Content); i += 2 {
			k, err := l.value(n.Content[i], depth+1)
			if err != nil {
				return nil, err
			}
			v, err := l.value(n.Content[i+1], depth+1)
			if err != nil {
				return nil, err
			}
			out.Set(pyStr(k), v)
		}
		return out, nil
	case yaml.ScalarNode:
		return yamlScalarValue(n)
	case yaml.AliasNode:
		return nil, &untrustedYAMLError{"YAML aliases are not accepted here"}
	case yaml.DocumentNode:
	}
	return nil, &untrustedYAMLError{fmt.Sprintf("unknown YAML node kind %d", n.Kind)}
}

func yamlScalarValue(n *yaml.Node) (any, error) {
	switch n.ShortTag() {
	case "!!null":
		return nil, nil
	case "!!bool":
		var b bool
		if err := n.Decode(&b); err != nil {
			return nil, &untrustedYAMLError{err.Error()}
		}
		return b, nil
	case "!!int":
		var i int64
		if err := n.Decode(&i); err != nil {
			return nil, &untrustedYAMLError{err.Error()}
		}
		return jsonInt(i), nil
	case "!!float":
		var f float64
		if err := n.Decode(&f); err != nil {
			return nil, &untrustedYAMLError{err.Error()}
		}
		if math.IsInf(f, 0) || math.IsNaN(f) {
			return n.Value, nil
		}
		return wirejson.Float(f), nil
	}
	return n.Value, nil
}

func jsonInt(i int64) any { return json.Number(strconv.FormatInt(i, 10)) }

// validationText is str(ValidationError) without the input values.
func validationText(model string, errs []httpx.FieldError) string {
	noun := "error"
	if len(errs) != 1 {
		noun = "errors"
	}
	var b strings.Builder
	fmt.Fprintf(&b, "%d validation %s for %s", len(errs), noun, model)
	for _, e := range errs {
		if len(e.Loc) > 0 {
			parts := make([]string, len(e.Loc))
			for i, p := range e.Loc {
				parts[i] = fmt.Sprint(p)
			}
			fmt.Fprintf(&b, "\n%s", strings.Join(parts, "."))
		}
		fmt.Fprintf(&b, "\n  %s [type=%s]", e.Msg, e.Type)
	}
	return b.String()
}

// ParseBundle is parse_bundle: YAML or JSON source text into a bundle.
func ParseBundle(text string) (Bundle, error) {
	if pyStrip(text) == "" {
		return Bundle{}, &BundleParseError{"empty package source"}
	}
	data, err := loadUntrustedYAML(text, bundleMaxNodes, BundleMaxBytes)
	if err != nil {
		return Bundle{}, &BundleParseError{"invalid YAML/JSON: " + err.Error()}
	}
	if _, ok := data.(wirejson.Object); !ok {
		return Bundle{}, &BundleParseError{"package must be a mapping at the top level"}
	}
	var c checker
	b, ok := bundleFrom(&c, data, nil)
	if !ok {
		return Bundle{}, &BundleParseError{validationText("Bundle", c.errs)}
	}
	return b, nil
}

// CheckFolderPath is check_folder_path: a relative POSIX path without
// empty, '.' or '..' segments.
func CheckFolderPath(path string) error {
	if path == "" || strings.HasPrefix(path, "/") || strings.Contains(path, "\\") || driveLetterRe.MatchString(path) {
		return &BundleParseError{fmt.Sprintf("invalid path '%s': must be a relative POSIX path", path)}
	}
	for _, part := range strings.Split(path, "/") {
		if part == "" || part == "." || part == ".." {
			return &BundleParseError{fmt.Sprintf("invalid path '%s': empty, '.' or '..' segment", path)}
		}
	}
	return nil
}

// FolderSize is the bytes of an agent folder's paths and texts.
func FolderSize(files StrPairs) int {
	n := 0
	for _, f := range files {
		n += len(f.Key) + len(f.Value)
	}
	return n
}

func yamlMapping(path, text string) (wirejson.Object, error) {
	data, err := loadUntrustedYAML(text, bundleMaxNodes, folderYAMLBytes)
	if err != nil {
		return nil, &BundleParseError{path + ": " + err.Error()}
	}
	if data == nil {
		return wirejson.Object{}, nil
	}
	o, ok := data.(wirejson.Object)
	if !ok {
		return nil, &BundleParseError{path + ": must be a mapping at the top level"}
	}
	return o, nil
}

func folderFrontmatter(path, text string) (wirejson.Object, string, error) {
	m := frontmatterRe.FindStringSubmatch(text)
	if m == nil {
		return wirejson.Object{}, text, nil
	}
	meta, err := yamlMapping(path, m[1])
	return meta, m[2], err
}

func yamlStem(name string) (string, bool) {
	for _, suffix := range []string{".yaml", ".yml"} {
		if strings.HasSuffix(name, suffix) {
			return strings.TrimSuffix(name, suffix), true
		}
	}
	return "", false
}

func objectWith(base wirejson.Object, spec wirejson.Object, after ...wirejson.Member) wirejson.Object {
	out := append(wirejson.Object{}, base...)
	for _, m := range spec {
		out.Set(m.Key, m.Value)
	}
	for _, m := range after {
		out.Set(m.Key, m.Value)
	}
	return out
}

// LoadBundleFolder is one bundle from a folder: agentarea.yaml and the files
// it selects; files outside the bundle come back as WARN issues.
func LoadBundleFolder(files StrPairs) (Bundle, []PreviewIssue, error) {
	for _, f := range files {
		if err := CheckFolderPath(f.Key); err != nil {
			return Bundle{}, nil, err
		}
	}
	if _, entry := files.Get(EntryFile); !entry {
		msg := "agentarea.yaml: missing; the folder root must hold agentarea.yaml"
		if _, oneAgent := files.Get("agent.yaml"); oneAgent {
			msg += "; the one-agent agent.yaml layout is no longer read: move the agent to agents/<key>.md under an agentarea.yaml (ADR-0060)"
		}
		return Bundle{}, nil, &BundleParseError{msg}
	}
	return loadEntryFolder(files)
}
