package workload

import (
	"archive/tar"
	"bytes"
	"errors"
	"io"
	"testing"
)

func archive(t *testing.T, entries ...tar.Header) []byte {
	t.Helper()
	var buf bytes.Buffer
	w := tar.NewWriter(&buf)
	for _, h := range entries {
		if h.Typeflag == tar.TypeReg {
			h.Size = int64(len("body"))
		}
		if err := w.WriteHeader(&h); err != nil {
			t.Fatal(err)
		}
		if h.Typeflag == tar.TypeReg {
			if _, err := w.Write([]byte("body")); err != nil {
				t.Fatal(err)
			}
		}
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestNormalizeStateKeepsFilesTheServerCanWrite(t *testing.T) {
	in := archive(t,
		tar.Header{Name: "state/", Typeflag: tar.TypeDir, Mode: 0o700},
		tar.Header{Name: "state/launch.json", Typeflag: tar.TypeReg, Mode: 0o600, Uid: 501},
		tar.Header{Name: "state/lock", Typeflag: tar.TypeSymlink, Linkname: "/etc/passwd"},
		tar.Header{Name: "state/profile/", Typeflag: tar.TypeDir, Mode: 0o700})
	out, err := NormalizeState(in, "state")
	if err != nil {
		t.Fatal(err)
	}
	r := tar.NewReader(bytes.NewReader(out))
	got := map[string]int64{}
	for {
		h, err := r.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			t.Fatal(err)
		}
		if h.Uid != 0 || h.Linkname != "" {
			t.Errorf("%s kept owner %d or link %q", h.Name, h.Uid, h.Linkname)
		}
		got[h.Name] = h.Mode
	}
	if len(got) != 2 || got["launch.json"] != 0o666 || got["profile/"] != 0o777 {
		t.Errorf("entries = %v", got)
	}
}

func TestNormalizeStateRefusesWhatIsNotTheServersFiles(t *testing.T) {
	for name, in := range map[string][]byte{
		"parent":   archive(t, tar.Header{Name: "../x", Typeflag: tar.TypeReg}),
		"absolute": archive(t, tar.Header{Name: "/x", Typeflag: tar.TypeReg}),
		"nested":   archive(t, tar.Header{Name: "a/../../x", Typeflag: tar.TypeReg}),
		"garbage":  bytes.Repeat([]byte("x"), 2048),
	} {
		var refused *StateError
		if _, err := NormalizeState(in, ""); !errors.As(err, &refused) {
			t.Errorf("%s: err = %v, want a StateError", name, err)
		}
	}
}

func TestValidateStatePath(t *testing.T) {
	if err := ValidateStatePath("/state"); err != nil {
		t.Error(err)
	}
	for _, p := range []string{"", "/", "state", "/a/../b", "/state/", "/etc/x", "/proc", "/a:b"} {
		if ValidateStatePath(p) == nil {
			t.Errorf("%q accepted", p)
		}
	}
}

func TestNormalizeStateKeepsAHardLinksContent(t *testing.T) {
	out, err := NormalizeState(archive(t, tar.Header{Name: "state/a", Typeflag: tar.TypeReg},
		tar.Header{Name: "state/b", Typeflag: tar.TypeLink, Linkname: "state/a"}), "state")
	if err != nil {
		t.Fatal(err)
	}
	if n := bytes.Count(out, []byte("body")); n != 2 {
		t.Errorf("%d files have the content, want 2", n)
	}
}
