package authz

import (
	"bufio"
	"os"
	"strings"
	"testing"
)

// modelRelations are the relations model.fga defines, by type.
func modelRelations(t *testing.T) map[string]map[string]bool {
	t.Helper()
	f, err := os.Open("../../profiles/cluster/authz/model/model.fga")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	out := map[string]map[string]bool{}
	current := ""
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if name, ok := strings.CutPrefix(line, "type "); ok {
			current = strings.TrimSpace(name)
			out[current] = map[string]bool{}
			continue
		}
		if rest, ok := strings.CutPrefix(line, "define "); ok && current != "" {
			name, _, _ := strings.Cut(rest, ":")
			out[current][strings.TrimSpace(name)] = true
		}
	}
	if err := sc.Err(); err != nil {
		t.Fatal(err)
	}
	return out
}

func TestEveryCatalogPermissionIsARelationOfTheModel(t *testing.T) {
	model := modelRelations(t)
	seen := map[string]bool{}
	for _, p := range Catalog() {
		if seen[p.Name] {
			t.Errorf("%s is in the catalog twice", p.Name)
		}
		seen[p.Name] = true
		if !model[p.ObjectType][p.Relation] {
			t.Errorf("%s: %s#%s is not defined in model.fga", p.Name, p.ObjectType, p.Relation)
		}
	}
}

func TestPredefinedFolderRolesAreRelationsOfTheModel(t *testing.T) {
	model := modelRelations(t)
	for _, role := range []string{FolderViewer, FolderEditor, FolderManager, AppsViewer, AppsOperator} {
		rels, ok := FolderRelations(role)
		if !ok {
			rels, ok = AppRelations(role)
		}
		if !ok || len(rels) == 0 {
			t.Fatalf("%s is no role", role)
		}
		for _, rel := range rels {
			if !model[TypeProject][rel] {
				t.Errorf("%s: project#%s is not defined in model.fga", role, rel)
			}
		}
	}
	if !model[TypeResource][RelSharedIn] {
		t.Errorf("resource#%s is not defined in model.fga", RelSharedIn)
	}
}
