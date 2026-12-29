package mcpclient

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/url"
	"path"
	"strings"
)

func decodeNumbers(raw []byte, v any) error {
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	return dec.Decode(v)
}

// StandaloneMetaKey is the _meta key a server sets, to true, on a tool that
// opens its MCP App outside a conversation; the webapp lists such apps.
const StandaloneMetaKey = "ai.agentarea/standalone"

// BuiltFromFilesMetaKey is the _meta key the app runtime sets, to true, on the
// tool that opens an app published from files; the webapp then offers to have
// an agent change it.
const BuiltFromFilesMetaKey = "ai.agentarea/built-from-files"

// PageMetaKey, PageAuthorMetaKey and TilesMetaKey are the _meta keys of an app
// the platform serves itself: its version and the id of the user who published
// it, strings, on a tool whose screen is a live page (it reads the viewer's
// connections through the page around it), and the list of its tiles, on the
// tool that opens the app. The webapp takes them only from connections of
// transport "page".
const (
	PageMetaKey       = "ai.agentarea/page"
	PageAuthorMetaKey = "ai.agentarea/page-author"
	TilesMetaKey      = "ai.agentarea/tiles"
)

// SerializeTool is serialize_mcp_tool: the stored shape of a listed tool
// (name, description, inputSchema, title, the hints the server set, and of
// _meta only the MCP Apps ui, with the flat ui/resourceUri folded in, and
// StandaloneMetaKey and BuiltFromFilesMetaKey when true, and the keys of
// an app of pages when set).
func SerializeTool(t map[string]any) map[string]any {
	out := map[string]any{"name": t["name"]}
	desc, _ := t["description"].(string)
	out["description"] = desc
	schema, ok := t["inputSchema"].(map[string]any)
	if !ok || schema == nil {
		schema = map[string]any{}
	}
	out["inputSchema"] = schema
	if title, ok := t["title"].(string); ok && title != "" {
		out["title"] = title
	}
	if ann, ok := t["annotations"].(map[string]any); ok {
		kept := map[string]any{}
		for k, v := range ann {
			if v != nil {
				kept[k] = v
			}
		}
		if len(kept) > 0 {
			out["annotations"] = kept
		}
	}
	if meta, ok := t["_meta"].(map[string]any); ok {
		ui := map[string]any{}
		if m, ok := meta["ui"].(map[string]any); ok {
			for k, v := range m {
				ui[k] = v
			}
		}
		if _, has := ui["resourceUri"]; !has {
			if v, ok := meta["ui/resourceUri"]; ok {
				ui["resourceUri"] = v
			}
		}
		kept := map[string]any{}
		if len(ui) > 0 {
			kept["ui"] = ui
		}
		for _, key := range []string{StandaloneMetaKey, BuiltFromFilesMetaKey} {
			if meta[key] == true {
				kept[key] = true
			}
		}
		for _, key := range []string{PageMetaKey, PageAuthorMetaKey} {
			if v, ok := meta[key].(string); ok && v != "" {
				kept[key] = v
			}
		}
		if tiles, ok := meta[TilesMetaKey].([]any); ok && len(tiles) > 0 {
			kept[TilesMetaKey] = tiles
		}
		if len(kept) > 0 {
			out["_meta"] = kept
		}
	}
	return out
}

// File is a file a tool result carried: inline (an image or audio block, an
// embedded resource's blob), decoded from the base64 the server sent, or
// Linked: a resource_link to an http(s) URL, which the caller fetches as a
// stream and Data stays nil. Name is the resource's name, else the last
// segment of its URI; empty when neither names it.
type File struct {
	Name     string
	URI      string
	MimeType string
	Data     []byte
	Linked   bool
}

// IsFetchable reports a URI a linked file is fetched from over HTTP.
func IsFetchable(uri string) bool {
	u, err := url.Parse(uri)
	return err == nil && (u.Scheme == "http" || u.Scheme == "https") && u.Host != ""
}

// fileName is the last path segment of uri, unescaped; "" when it has none.
func fileName(uri string) string {
	u, err := url.Parse(uri)
	if err != nil || u.Path == "" || strings.HasSuffix(u.Path, "/") {
		return ""
	}
	return path.Base(u.Path)
}

// SplitContent is the result's text and the files it carried inline. Every
// file is named in the text where it appeared.
func SplitContent(blocks []map[string]any) (string, []File) {
	var parts []string
	var files []File
	file := func(mime, encoded, uri, name string) {
		if mime == "" {
			mime = "application/octet-stream"
		}
		data, err := base64.StdEncoding.DecodeString(encoded)
		if err != nil {
			parts = append(parts, fmt.Sprintf("[file omitted: %s data is not base64]", mime))
			return
		}
		if name == "" {
			name = fileName(uri)
		}
		files = append(files, File{Name: name, URI: uri, MimeType: mime, Data: data})
		label := mime
		if uri != "" {
			label = mime + " " + uri
		}
		parts = append(parts, fmt.Sprintf("[file %d: %s]", len(files), label))
	}
	str := func(m map[string]any, k string) string { s, _ := m[k].(string); return s }
	for _, b := range blocks {
		switch str(b, "type") {
		case "text":
			parts = append(parts, str(b, "text"))
		case "image", "audio":
			file(str(b, "mimeType"), str(b, "data"), "", "")
		case "resource":
			r, _ := b["resource"].(map[string]any)
			if blob, ok := r["blob"].(string); ok {
				file(str(r, "mimeType"), blob, str(r, "uri"), str(r, "name"))
				continue
			}
			parts = append(parts, fmt.Sprintf("[resource %s]\n%s", str(r, "uri"), str(r, "text")))
		case "resource_link":
			uri := str(b, "uri")
			if !IsFetchable(uri) {
				parts = append(parts, fmt.Sprintf("[resource link %s]", uri))
				continue
			}
			mime, name := str(b, "mimeType"), str(b, "name")
			if mime == "" {
				mime = "application/octet-stream"
			}
			if name == "" {
				name = fileName(uri)
			}
			files = append(files, File{Name: name, URI: uri, MimeType: mime, Linked: true})
			parts = append(parts, fmt.Sprintf("[file %d: %s %s]", len(files), mime, uri))
		default:
			raw, _ := json.Marshal(b)
			parts = append(parts, string(raw))
		}
	}
	return strings.Join(parts, "\n"), files
}
