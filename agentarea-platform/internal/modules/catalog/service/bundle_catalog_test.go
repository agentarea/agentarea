package service

// The bundles the registry publishes must stay installable. testdata/catalog-bundles
// holds them as agentarea-backoffice publishes them (see its README); this
// test plans each one into an empty workspace with the owners' real pure checks
// in place of the fakes': a toolset the agents module no longer offers, a rule
// governance cannot enforce, a skill or inline OpenAPI spec that does not parse
// blocks here, not on a customer's install. When it fails after a toolset or
// rule change, fix the bundle in agentarea-backoffice and refresh the fixtures.

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/authn"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/httpx/wirejson"
	catalogapi "github.com/agentarea/agentarea/agentarea-platform/internal/modules/catalog/api"

	// The guard applies the owners' real checks, the ones app wires into a deploy;
	// only a test reaches past their api packages for them.
	agentsvc "github.com/agentarea/agentarea/agentarea-platform/internal/modules/agents/service"   //nolint:depguard // see above
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/connections/openapispec"   //nolint:depguard // see above
	govsvc "github.com/agentarea/agentarea/agentarea-platform/internal/modules/governance/service" //nolint:depguard // see above
)

// catalogAgents refuses an unknown toolset as agents' AgentProblem does: a
// toolset is known when the code toolset registry offers it to agents. The
// model and client checks that follow it there need a workspace's rows.
type catalogAgents struct{ *fakeBundleAgents }

func (a catalogAgents) AgentProblem(ctx context.Context, c authn.Caller, cfg catalogapi.BundleAgentConfig) (string, error) {
	known := agentsvc.CodeCatalogue{}.Names()
	var unknown []string
	for _, t := range cfg.Toolsets {
		if !slices.Contains(known, t.Name) {
			unknown = append(unknown, t.Name)
		}
	}
	if len(unknown) > 0 {
		return "unknown toolset(s): " + strings.Join(unknown, ", "), nil
	}
	return a.fakeBundleAgents.AgentProblem(ctx, c, cfg)
}

func (catalogAgents) SkillProblem(content string) string {
	return agentsvc.BundleAgents{}.SkillProblem(content)
}
func (catalogAgents) SkillDescription(content string) string {
	return agentsvc.BundleAgents{}.SkillDescription(content)
}
func (catalogAgents) SkillMainFile(paths []string) (string, bool) {
	return agentsvc.BundleAgents{}.SkillMainFile(paths)
}

// catalogRules asks governance whether it can enforce a rule.
type catalogRules struct{ *fakeBundleRules }

func (catalogRules) RuleProblem(r catalogapi.BundleRule) string {
	return govsvc.BundleRules{}.RuleProblem(r)
}

// catalogOpenAPIs checks a connection's URL variables and inline spec as
// connections' OpenAPIProblem does, short of resolving its hosts.
type catalogOpenAPIs struct{ *fakeBundleOpenAPIs }

func (catalogOpenAPIs) OpenAPIProblem(_ context.Context, _ authn.Caller, spec catalogapi.BundleOpenAPISpec) (string, error) {
	vars := make([]string, len(spec.Variables))
	for i, v := range spec.Variables {
		vars[i] = v.Name
	}
	if err := openapispec.CheckURLVariables(spec.BaseURL, vars); err != nil {
		return err.Error(), nil
	}
	if spec.Spec != nil {
		query := map[string]bool{}
		for _, q := range spec.Query {
			query[q.Name] = true
		}
		if _, err := openapispec.ParseSpec(spec.Spec, query); err != nil {
			return err.Error(), nil
		}
	}
	return "", nil
}

// billedIn is the demo models in a deployment that bills in currency.
type billedIn struct {
	fakeModelNames
	currency string
}

func (m billedIn) BillingCurrency() string { return m.currency }

// catalogCurrency is the deployment a published bundle is for: ru-* on the
// Russian one, which bills in RUB; the rest on the international one, in USD.
func catalogCurrency(file string) string {
	if strings.HasPrefix(file, "ru-") {
		return "RUB"
	}
	return "USD"
}

func TestPublishedCatalogBundlesInstall(t *testing.T) {
	files, err := filepath.Glob(filepath.Join("testdata", "catalog-bundles", "*.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	if len(files) == 0 {
		t.Fatal("no bundles in testdata/catalog-bundles")
	}
	for _, path := range files {
		file := filepath.Base(path)
		t.Run(strings.TrimSuffix(file, ".yaml"), func(t *testing.T) {
			raw, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			b, err := ParseBundle(string(raw))
			if err != nil {
				t.Fatalf("parse: %v", err)
			}
			f := newDeployFixture(t)
			d := &f.w.b.d
			d.Agents = catalogAgents{f.agents}
			d.Rules = catalogRules{f.rules}
			d.OpenAPIs = catalogOpenAPIs{f.openapis}
			d.ModelNames = billedIn{demoModels(), catalogCurrency(file)}
			// The model an installer picks; every published bundle asks for one.
			supplied := wirejson.Object{{Key: "model", Value: "GPT"}}
			p, err := (&bundleAnalyzer{existence: f.w, checks: f.w, shapes: f.w.b.shapes(), supplied: supplied}).analyze(context.Background(), &b)
			if err != nil {
				t.Fatalf("analyze: %v", err)
			}
			var blocks []string
			for _, is := range p.Blocks() {
				blocks = append(blocks, is.Message)
			}
			if len(blocks) > 0 || !p.Installable {
				t.Errorf("%s does not install (billing %s):\n  %s", file, catalogCurrency(file), strings.Join(blocks, "\n  "))
			}
			if missing := requiredSetupErrors(&b, effectiveSetup(&b, supplied, nil), nil); len(missing) > 0 {
				for _, is := range missing {
					t.Errorf("%s: %s", file, is.Message)
				}
			}
		})
	}
}
