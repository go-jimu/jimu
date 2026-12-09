# Change log

## v0.2.0

- Added: `jimu lint` runs the rules on a service. It loads packages with
  the `integration` build tag and test files, builds the project model
  (package roles, capabilities, known components symbols, contracts
  recognised from generated-code headers and embedded descriptors), runs
  each rule per package in parallel, and on a full run (`./...` from the
  module root) runs global rules and checks exemptions. Findings print as
  text or `--json` with an `explain` pointer; `--rules` selects rules or
  `group/*`; exit codes 0, 1, 2.
- Added: exemptions in `jimu.lint.json` with rule, scope (package, file,
  `file:Symbol`, `table:<name>`), count, reason and optional `until`. Full
  runs fail on stale and over-count entries; an expired entry fails a change
  touching its scope (compared with `--base`, default
  `origin/$GITHUB_BASE_REF` or `origin/HEAD`) and warns otherwise;
  `contract/*` entries are rejected.
- Added: `jimu explain` lists every rule and topic, a group, a rule with its
  metadata and document, or a topic: `workflow` and the judgment topics
  (aggregate boundaries, best-effort vs must-run, optimistic vs pessimistic
  locking, ports and ACLs, read models, polling deadlines, expand/contract).
- Added (experimental, warns): `arch/context-isolation`,
  `arch/layer-direction`, `arch/domain-denylist`,
  `arch/core-no-contrib-or-sdk`, `arch/provider-placement`,
  `arch/contract-visibility`, `arch/entrypoint-and-pkg-isolation`,
  `arch/no-generic-package-names`, `arch/forbidden-deps` and
  `test/no-prod-import-test-pkgs`, all through the import policy table. They
  check production files; `arch/forbidden-deps` checks test files too.
- Changed: `arch/contract-visibility` costs `syntax`, since contracts are
  recognised from generated files without type checking; the rules' Checks
  texts in `docs/rules.md` state the target layout. `arch/core-no-contrib-or-sdk`
  also keeps `net/http` out of application, as the template's architecture
  test did.

## v0.1.0

- Changed (breaking): replaced the 2022 interactive prototype, which
  downloaded the template's master branch and rewrote its module path, with
  the skeleton of the planned CLI. `new`, `add`, `lint` and `explain` exist
  and report that they are not implemented yet; see `docs/architecture.md`
  for the design and `docs/rules.md` for the rule catalog and its status.
