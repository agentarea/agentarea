package workload

import (
	"archive/tar"
	"bytes"
	"errors"
	"io"
	"maps"
	"strings"
	"testing"
)

func archiveOf(t *testing.T, files ...[2]string) []byte {
	t.Helper()
	var buf bytes.Buffer
	w := tar.NewWriter(&buf)
	for _, f := range files {
		h := &tar.Header{Name: f[0], Typeflag: tar.TypeReg, Size: int64(len(f[1])), Mode: 0o600}
		if strings.HasSuffix(f[0], "/") {
			h.Typeflag = tar.TypeDir
		}
		if err := w.WriteHeader(h); err != nil {
			t.Fatal(err)
		}
		if _, err := io.WriteString(w, f[1]); err != nil {
			t.Fatal(err)
		}
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestMergedStateHasEachNameOnce(t *testing.T) {
	base := archiveOf(t, [2]string{"a", "old"}, [2]string{"keep", "k"}, [2]string{"d/", ""}, [2]string{"d/x", "x"}, [2]string{"f", "file"}, [2]string{"g", "file"})
	added := archiveOf(t, [2]string{"a", "new"}, [2]string{"d", "now a file"}, [2]string{"f/y", "now a directory"}, [2]string{"g/", ""})
	merged, err := MergeState(base, added)
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]string{}
	if err := eachEntry(merged, func(h *tar.Header, r io.Reader) error {
		if _, twice := got[h.Name]; twice {
			t.Errorf("%s is there twice", h.Name)
		}
		b, err := io.ReadAll(r)
		got[h.Name] = string(b)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if want := map[string]string{"a": "new", "keep": "k", "d": "now a file", "f/y": "now a directory", "g/": ""}; !maps.Equal(got, want) {
		t.Errorf("merged %v", got)
	}
	half := strings.Repeat("x", MaxStateBytes/2+1)
	var refused *StateError
	if _, err := MergeState(archiveOf(t, [2]string{"a", half}), archiveOf(t, [2]string{"b", half})); !errors.As(err, &refused) {
		t.Errorf("two archives past the limit together: %v", err)
	}
}
