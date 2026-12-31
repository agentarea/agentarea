package service

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"io"
	"maps"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"

	"go.yaml.in/yaml/v3"

	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/connections/domain"
)

// The files every app has.
const (
	AppManifestFile = "app.yaml"
	AppIndexFile    = "index.html"
)

const (
	maxAppName      = 60
	maxAppAbout     = 300
	maxAppBytes     = 400_000
	maxAppUses      = 10
	maxAppUsesTools = 20
	maxAppViews     = 10
	maxAppTiles     = 12
)

// WorkspaceSource is the name in uses that means the workspace itself, not a
// connection.
const WorkspaceSource = "agentarea"

// AppUse is a connection an app reads: the read-only tools it calls as whoever
// is looking, and why. Its key in uses is the name the pages call it by.
type AppUse struct {
	Why  string   `yaml:"why"`
	Read []string `yaml:"read"`
	// Connection is the connection's name or id; empty when the key is it.
	Connection string `yaml:"connection"`
}

// Target is the name or id of the connection the pages call name.
func (u AppUse) Target(name string) string {
	if u.Connection != "" {
		return u.Connection
	}
	return name
}

// AppView is another screen of an app, opened and placed on its own.
type AppView struct {
	Page  string `yaml:"page"`
	Title string `yaml:"title"`
}

// AppTile is a small view of an app for a dashboard, drawn for one size.
type AppTile struct {
	Page  string `yaml:"page"`
	Title string `yaml:"title"`
	// Size is small, medium or large.
	Size string `yaml:"size"`
	// Opens is the page of the app the tile leads to; empty is index.html.
	Opens string `yaml:"opens"`
}

// AppManifest is app.yaml: who the app is and what it needs. How it runs
// follows from it: with Tables it keeps data and gets a server of its own,
// without them it is only screens, which the platform serves itself.
type AppManifest struct {
	Name  string            `yaml:"name"`
	About string            `yaml:"about"`
	Lang  string            `yaml:"lang"`
	Uses  map[string]AppUse `yaml:"uses"`
	Views []AppView         `yaml:"views"`
	Tiles []AppTile         `yaml:"tiles"`
	// Tile is the page of a single tile, medium and named after the app.
	Tile string `yaml:"tile"`
	// Tables and Reminders are the app runtime's to read.
	Tables    yaml.Node `yaml:"tables"`
	Reminders yaml.Node `yaml:"reminders"`
}

// KeepsData reports whether the app has tables of its own.
func (m AppManifest) KeepsData() bool { return !m.Tables.IsZero() }

var (
	appLang     = regexp.MustCompile(`^[a-z]{2,3}(-[A-Za-z0-9]{2,8})*$`)
	appViewPage = regexp.MustCompile(`^[a-z][a-z0-9_]{0,30}\.html$`)
	markup      = regexp.MustCompile(`<\w`)
)

func badApp(format string, a ...any) error {
	return &domain.Invalid{Msg: fmt.Sprintf(format, a...)}
}

// ParseApp reads and checks an app's files. Of an app that keeps data it
// checks only what the app runtime does not.
func ParseApp(files map[string]string) (AppManifest, error) {
	var m AppManifest
	dec := yaml.NewDecoder(bytes.NewReader([]byte(files[AppManifestFile])))
	dec.KnownFields(true)
	if err := dec.Decode(&m); errors.Is(err, io.EOF) {
		return m, badApp("app.yaml is missing or empty")
	} else if err != nil {
		return m, badApp("app.yaml: %v", err)
	}
	m.Name, m.About = strings.TrimSpace(m.Name), strings.TrimSpace(m.About)
	switch {
	case m.Name == "":
		return m, badApp("app.yaml: name is missing")
	case utf8.RuneCountInString(m.Name) > maxAppName:
		return m, badApp("app.yaml: name is longer than %d characters", maxAppName)
	case m.About == "":
		return m, badApp("app.yaml: about is missing: say in one sentence what the app shows")
	case utf8.RuneCountInString(m.About) > maxAppAbout:
		return m, badApp("app.yaml: about is longer than %d characters", maxAppAbout)
	}
	if m.Lang == "" {
		m.Lang = "en"
	}
	if !appLang.MatchString(m.Lang) {
		return m, badApp("app.yaml: lang %q is not a language code", m.Lang)
	}
	if m.KeepsData() && (len(m.Uses) > 0 || len(m.Views) > 0 || len(m.Tiles) > 0 || m.Tile != "") {
		return m, badApp("app.yaml: an app with tables has one screen, index.html; uses, views and tiles are for an app without tables")
	}
	if !m.KeepsData() && !m.Reminders.IsZero() {
		return m, badApp("app.yaml: reminders need tables")
	}
	if err := m.checkUses(); err != nil {
		return m, err
	}
	return m, m.checkFiles(files)
}

// BindUses is an app's files with the connections its pages call by name set:
// ids by name in uses. A name without one stays as written.
func BindUses(files map[string]string, ids map[string]string) (map[string]string, error) {
	var doc yaml.Node
	if err := yaml.Unmarshal([]byte(files[AppManifestFile]), &doc); err != nil {
		return nil, badApp("app.yaml: %v", err)
	}
	if len(doc.Content) == 0 {
		return files, nil
	}
	bound := false
	uses := mapped(doc.Content[0], "uses")
	for _, name := range slices.Sorted(maps.Keys(ids)) {
		use := mapped(uses, name)
		if use == nil || use.Kind != yaml.MappingNode || ids[name] == "" {
			continue
		}
		id := &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: ids[name]}
		use.Content = append(use.Content, &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: "connection"}, id)
		bound = true
	}
	if !bound {
		return files, nil
	}
	text, err := yaml.Marshal(&doc)
	if err != nil {
		return nil, err
	}
	out := maps.Clone(files)
	out[AppManifestFile] = string(text)
	return out, nil
}

// mapped is the value of key in the mapping n, nil when there is none.
func mapped(n *yaml.Node, key string) *yaml.Node {
	if n == nil || n.Kind != yaml.MappingNode {
		return nil
	}
	for i := 0; i+1 < len(n.Content); i += 2 {
		if n.Content[i].Value == key {
			return n.Content[i+1]
		}
	}
	return nil
}

func (m AppManifest) checkUses() error {
	if len(m.Uses) > maxAppUses {
		return badApp("app.yaml: uses names more than %d connections", maxAppUses)
	}
	for _, name := range slices.Sorted(maps.Keys(m.Uses)) {
		use := m.Uses[name]
		switch {
		case strings.TrimSpace(use.Why) == "":
			return badApp("app.yaml: uses.%s.why is missing: people read it before they allow the app", name)
		case name == WorkspaceSource && use.Connection != "":
			return badApp("app.yaml: uses.%s is the workspace itself: call the connection something else", name)
		case len(use.Read) == 0:
			return badApp("app.yaml: uses.%s.read lists no tools", name)
		case len(use.Read) > maxAppUsesTools:
			return badApp("app.yaml: uses.%s.read lists more than %d tools", name, maxAppUsesTools)
		}
	}
	return nil
}

// checkFiles holds the files to what app.yaml names: each page is there, and nothing else is.
func (m AppManifest) checkFiles(files map[string]string) error {
	pages := map[string]bool{AppIndexFile: true}
	name := func(page, field string) error {
		switch {
		case !appViewPage.MatchString(page):
			return badApp("app.yaml: %s: %q is not a page name such as week.html: a-z, 0-9 and _", field, page)
		case pages[page]:
			return badApp("app.yaml: %s: %s is already a screen of the app", field, page)
		}
		pages[page] = true
		return nil
	}
	if len(m.Views) > maxAppViews {
		return badApp("app.yaml: more than %d views", maxAppViews)
	}
	for _, v := range m.Views {
		if err := name(v.Page, "views"); err != nil {
			return err
		}
		if v.Tool() == AppOpenTool {
			return badApp("app.yaml: views: open.html is taken by index.html; name the page something else")
		}
		if strings.TrimSpace(v.Title) == "" {
			return badApp("app.yaml: views: %s has no title", v.Page)
		}
	}
	if err := m.checkTiles(name); err != nil {
		return err
	}
	size := 0
	for _, page := range slices.Sorted(maps.Keys(pages)) {
		if !markup.MatchString(files[page]) {
			return badApp("%s is missing or has no markup", page)
		}
	}
	for _, f := range slices.Sorted(maps.Keys(files)) {
		if f != AppManifestFile && !pages[f] {
			return badApp("%s is not a file app.yaml names", f)
		}
		size += len(files[f])
	}
	if size > maxAppBytes {
		return badApp("The app's files are %d KB together, over %d KB", size/1000, maxAppBytes/1000)
	}
	return nil
}

// checkTiles holds each tile to a page of its own (name takes it), a title, a size and a screen to open.
func (m AppManifest) checkTiles(name func(page, field string) error) error {
	if m.Tile != "" {
		if len(m.Tiles) > 0 {
			return badApp("app.yaml: give tile or tiles, not both")
		}
		return name(m.Tile, "tile")
	}
	if len(m.Tiles) > maxAppTiles {
		return badApp("app.yaml: more than %d tiles", maxAppTiles)
	}
	for _, t := range m.Tiles {
		if err := name(t.Page, "tiles"); err != nil {
			return err
		}
		switch {
		case strings.TrimSpace(t.Title) == "":
			return badApp("app.yaml: tiles: %s has no title", t.Page)
		case t.Size != "small" && t.Size != "medium" && t.Size != "large":
			return badApp("app.yaml: tiles: the size of %s is small, medium or large", t.Page)
		case t.Opens != "" && t.Opens != AppIndexFile && !slices.ContainsFunc(m.Views, func(v AppView) bool { return v.Page == t.Opens }):
			return badApp("app.yaml: tiles: %s opens %s, which is not a screen in views", t.Page, t.Opens)
		}
	}
	return nil
}

// AllTiles are the app's tiles, however app.yaml gives them.
func (m AppManifest) AllTiles() []AppTile {
	if m.Tile != "" {
		return []AppTile{{Page: m.Tile, Title: m.Name, Size: "medium"}}
	}
	return m.Tiles
}

// Name is what the tile goes by in the app: a pin names it.
func (t AppTile) Name() string { return strings.TrimSuffix(t.Page, ".html") }

// Tool opens the screen the tile leads to.
func (t AppTile) Tool() string {
	if t.Opens == "" || t.Opens == AppIndexFile {
		return AppOpenTool
	}
	return AppView{Page: t.Opens}.Tool()
}

// Tool is the name of the tool that opens the view.
func (v AppView) Tool() string { return strings.TrimSuffix(v.Page, ".html") }

// AppOpenTool opens an app's main screen.
const AppOpenTool = "open"

// Page is one of the app's pages as a whole document: css, then what the app
// reads, in the declaration a live page carries (webapp lib/pages/live-page.ts),
// then the page itself.
func (m AppManifest) Page(css, body string) string {
	reads := make(map[string][]string, len(m.Uses))
	why := make(map[string]string, len(m.Uses))
	connections := map[string]string{}
	for name, use := range m.Uses {
		reads[name], why[name] = use.Read, use.Why
		if use.Connection != "" {
			connections[name] = use.Connection
		}
	}
	declared := map[string]any{"reads": reads, "why": why}
	if len(connections) > 0 {
		declared["connections"] = connections
	}
	needs, err := json.Marshal(declared)
	if err != nil {
		panic(err) // a map of strings always marshals
	}
	return `<!doctype html><html lang="` + html.EscapeString(m.Lang) + `"><head><meta charset="utf-8">` +
		`<meta name="viewport" content="width=device-width, initial-scale=1"><meta name="color-scheme" content="light dark">` +
		`<script type="application/json" id="agentarea">` + string(needs) + `</script><style>` + css + `</style></head><body>` + body + `</body></html>`
}
