package rules

import (
	"slices"
	"sort"
	"strings"
)

var registry = []Rule{
	contextIsolation,
	layerDirection,
	domainDenylist,
	coreNoContribOrSDK,
	providerPlacement,
	contractVisibility,
	entrypointAndPkgIsolation,
	pkgRuntimeModules,
	noGenericPackageNames,
	noRawDBInBusiness,
	appTransactorOnly,
	noNestedWithin,
	singleAggregatePerWithin,
	noBackgroundCtxInWithin,
	noExternalIOInWithin,
	dispatchInsideTx,
	publishPureTranslation,
	markDoneTail,
	eventJSONTags,
	eventValidateReceiver,
	handlerNameUnique,
	snapshotJSONTags,
	fingerprintNoSecret,
	scopeUnique,
	consumerUnique,
	publisherPlacement,
	kindUniqueAndPeriodic,
	noExecInfoInDomain,
	middlewareOrder,
	retryPredicateSafety,
	fsmContractRules,
	lastInFxOptions,
	runtimeNameUnique,
	noInit,
	contextModuleShape,
	handlersBoundInModule,
	handlerSingleDelegation,
	noInfraTagsInDomain,
	noValidateTagsOutsideDomain,
	changeThroughMethods,
	createThroughFactory,
	pureMapping,
	convertCopyMutableFields,
	noStaleAggregateReuse,
	cqrsQueryReadOnly,
	transportThinAdapter,
	portNoLifecycleMethods,
	outcomeUnknownBeforeCancel,
	noWrapperForAdoptedContracts,
	onePortPerAuthority,
	oopsAtOrigin,
	noPIIInLogsOrOops,
	useCtxAndLoggingError,
	noLogAndReturn,
	tableOwner,
	tableOwnerExclusive,
	columnsByTableRole,
	patchHeader,
	prohibitedTypesAndDDL,
	doDDLAndCapabilitySync,
	doHasTableName,
	noORMAutosync,
	capabilityAndTopicsSync,
	timeoutBudgets,
	protoLayout,
	contractBreaking,
	publicNoSecretFields,
	componentsV1,
	retractedDeps,
	readmePointers,
}

// All returns every registered rule in catalog order.
func All() []Rule {
	return append([]Rule(nil), registry...)
}

// Lookup returns the registered rule whose ID or deprecated alias is id.
func Lookup(id string) (Rule, bool) {
	return Find(registry, id)
}

// Find returns the rule in rules whose ID or deprecated alias is id.
func Find(rules []Rule, id string) (Rule, bool) {
	for _, r := range rules {
		if r.ID == id || slices.Contains(r.Aliases, id) {
			return r, true
		}
	}
	return Rule{}, false
}

// Renamed returns the notice for configuration that names rule r by its deprecated alias.
func Renamed(alias string, r Rule) string {
	return Message(alias+" is a deprecated ID of "+r.ID, Guidance{
		Design: "Configuration names each rule by its current ID",
		Change: "Write " + r.ID + " in place of " + alias,
	})
}

// Groups returns the names of the groups that have registered rules, sorted.
func Groups() []string {
	seen := map[string]bool{}
	var groups []string
	for _, r := range registry {
		if !seen[r.Group()] {
			seen[r.Group()] = true
			groups = append(groups, r.Group())
		}
	}
	sort.Strings(groups)
	return groups
}

// InGroup returns the registered rules of a group in catalog order.
func InGroup(group string) []Rule {
	var out []Rule
	for _, r := range registry {
		if r.Group() == group {
			out = append(out, r)
		}
	}
	return out
}

// Select returns the rules matched by comma-separated rule IDs or group/* patterns (an empty selector selects all), the items that match none, and a notice per deprecated alias.
func Select(selector string) ([]Rule, []string, []string) {
	return selectIn(registry, selector)
}

func selectIn(registry []Rule, selector string) ([]Rule, []string, []string) {
	if strings.TrimSpace(selector) == "" {
		return append([]Rule(nil), registry...), nil, nil
	}
	var (
		out     []Rule
		unknown []string
		notices []string
		picked  = map[string]bool{}
	)
	for _, item := range strings.Split(selector, ",") {
		item = strings.TrimSpace(item)
		matched := matchSelector(registry, item)
		if len(matched) == 0 {
			unknown = append(unknown, item)
		}
		if len(matched) == 1 && matched[0].ID != item && !strings.HasSuffix(item, "/*") {
			notices = append(notices, Renamed(item, matched[0]))
		}
		for _, r := range matched {
			if !picked[r.ID] {
				picked[r.ID] = true
				out = append(out, r)
			}
		}
	}
	return out, unknown, notices
}

func matchSelector(registry []Rule, item string) []Rule {
	if group, ok := strings.CutSuffix(item, "/*"); ok {
		var out []Rule
		for _, r := range registry {
			if r.Group() == group {
				out = append(out, r)
			}
		}
		return out
	}
	if r, ok := Find(registry, item); ok {
		return []Rule{r}
	}
	return nil
}
