package harness

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

const folderTurn, folderTask = "a3f1c2d4-0000-4000-8000-000000000061", "a3f1c2d4-0000-4000-8000-000000000062"

func TestAPersonalMachineWorksInItsOwnersFolderAndUploadsNothingOfIt(t *testing.T) {
	onPath(t)
	project := t.TempDir()
	if err := os.WriteFile(filepath.Join(project, "secret.txt"), []byte("mine"), 0o600); err != nil {
		t.Fatal(err)
	}
	folders := filepath.Join(t.TempDir(), "folders.json")
	if err := os.WriteFile(folders, []byte(`{"k1":`+jsonString(project)+`}`), 0o600); err != nil {
		t.Fatal(err)
	}
	p := newPlatform(t, Config{Harnesses: []string{"claude"}, Personal: true, Folders: folders})
	ws := p.connect("claude")
	next(t, ws)
	welcome(t, ws)
	send(t, ws, with(assignTurn(folderTurn, folderTask, "hi", true), "folder", "k1"))
	approveFirst(t, ws, folderTurn, true)
	f := until(t, ws, typed("turn.finished"))
	if last := f[len(f)-1]; last["status"] != "completed" {
		t.Fatalf("finished %v", last)
	}
	if readFile(t, filepath.Join(project, "out.txt")) != "made by claude" {
		t.Fatal("the turn did not work in the owner's folder")
	}
	if up := p.api.uploaded(); len(up) != 0 {
		t.Fatalf("uploaded %+v", up)
	}
}

func TestAFolderTheMachineDoesNotKnowFailsTheTurn(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "gone")
	folders := filepath.Join(t.TempDir(), "folders.json")
	if err := os.WriteFile(folders, []byte(`{"gone":`+jsonString(missing)+`,"rel":"src"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"other", "gone", "rel"} {
		if dir, _, err := turnDir(&Config{Root: t.TempDir(), Folders: folders}, &turnAssign{TaskID: folderTask, Folder: &key}); err == nil || strings.Contains(err.Error(), missing) {
			t.Errorf("%s works in %q: %v", key, dir, err)
		}
	}
	key := "k1"
	if _, _, err := turnDir(&Config{Root: t.TempDir()}, &turnAssign{TaskID: folderTask, Folder: &key}); err == nil {
		t.Error("a workspace's machine took a folder")
	}
	if _, err := New(Config{API: mustURL(t, "https://api.example"), Root: t.TempDir(), Harnesses: []string{"claude"}, Folders: folders}); err == nil {
		t.Error("a workspace's machine was given its owner's folders")
	}
}

func TestClaudeOnAPersonalMachineRunsInItsSandboxAwayFromTheMachinesKey(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	ssh := filepath.Join(home, ".ssh")
	if err := os.Mkdir(ssh, 0o700); err != nil {
		t.Fatal(err)
	}
	settings, err := claudeSettings(&Config{Root: "/data", Hidden: []string{"/state"}, Personal: true})
	if err != nil {
		t.Fatal(err)
	}
	box := obj(settings["sandbox"])
	if box["enabled"] != true || box["failIfUnavailable"] != true {
		t.Fatalf("sandbox %v", box)
	}
	if deny, _ := obj(box["filesystem"])["denyRead"].([]string); !slices.Contains(deny, "/state") || !slices.Contains(deny, "/data") || !slices.Contains(deny, ssh) {
		t.Fatalf("commands may read the machine's key: %v", box)
	}
	if rules, _ := obj(settings["permissions"])["deny"].([]string); !slices.Contains(rules, "Read(/"+ssh+"/**)") || !slices.Contains(rules, "Read(//data/profiles/**)") {
		t.Fatalf("file tools may read the owner's keys: %v", rules)
	}
	shared, err := claudeSettings(&Config{Root: "/data"})
	if err != nil || shared["sandbox"] != nil {
		t.Fatalf("a workspace's machine: %v, %v", shared, err)
	}
}

func TestCodexOnAPersonalMachineNeedsNoManagedProxyAndHasNoNetwork(t *testing.T) {
	config, err := codexConfig(&Config{Root: "/data", Hidden: []string{"/state"}, Personal: true}, "/data/profiles/u/codex", nil, true)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(config, "network_proxy") || !strings.Contains(config, "enabled = false") || !strings.Contains(config, `"/state" = "deny"`) {
		t.Fatal(config)
	}
}
