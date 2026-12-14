# Published catalog bundles

Copies of the bundles the registry publishes, for `TestPublishedCatalogBundlesInstall`
(`../../bundle_catalog_test.go`). The test plans every one into an empty workspace
with the owners' real checks and fails on any blocking issue, so a toolset, rule
or skill change that would make a published bundle uninstallable fails here first.
Bundles named `ru-*` are checked as on the Russian deployment (billing in RUB), the
rest as on the international one (billing in USD).

- Source: [`agentarea/agentarea-backoffice`](https://github.com/agentarea/agentarea-backoffice),
  `catalog/bundles/*.yaml` on `main`.
- Published to: `s3://agentarea-mcp-registry/registry/system/v2/bundles/` by the backoffice.

Do not edit these files here. Change the bundle in agentarea-backoffice, then
refresh the copies. From `agentarea-platform/`:

```bash
rm -f internal/modules/catalog/service/testdata/catalog-bundles/*.yaml && gh api 'repos/agentarea/agentarea-backoffice/contents/catalog/bundles?ref=main' --jq '.[] | select(.name | endswith(".yaml")) | .name' | while read -r f; do gh api -H 'Accept: application/vnd.github.raw' "repos/agentarea/agentarea-backoffice/contents/catalog/bundles/$f?ref=main" > "internal/modules/catalog/service/testdata/catalog-bundles/$f"; done
```

When the test fails after a platform change, either the change broke a published
bundle (fix the bundle in agentarea-backoffice, publish it, refresh the copies) or
the change is wrong.
