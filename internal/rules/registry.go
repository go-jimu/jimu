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
	entrypointAndRuntimeIsolation,
	runtimeModules,
	pkgShared,
	clientsLibrary,
	clientsShared,
	programBoundary,
	noGenericPackageNames,
	testCodeIsolation,
	noRawDBInBusiness,
	appTransactorOnly,
	noNestedWithin,
	noWithinInLoop,
	singleAggregatePerWithin,
	noBackgroundCtxInWithin,
	noGoroutineTxCtx,
	noExternalIOInWithin,
	outcomeUnknownBeforeCancel,
	dispatchInsideTx,
	dispatchRecordedEvents,
	publishPureTranslation,
	markDoneTail,
	eventJSONTags,
	eventValidateReceiver,
	handlerNameUnique,
	snapshotJSONTags,
	fingerprintNoSecret,
	scopeUnique,
	noLocalWriteInDo,
	consumerUnique,
	joinTxInsideTx,
	publisherPlacement,
	kindUniqueAndPeriodic,
	noExecInfoInDomain,
	middlewareOrder,
	retryPredicateSafety,
	fsmMustFreeze,
	fsmStateLabelFormat,
	fsmTransitionsOutsideInfra,
	contextModuleShape,
	handlersBoundInModule,
	lastInFxOptions,
	runtimeNameUnique,
	noInit,
	noBareGoroutineInBusiness,
	lifecycleContractShape,
	noManualSpanInBusiness,
	handlerSingleDelegation,
	noInfraTagsInDomain,
	validateTagsInDomainOrTransport,
	changeThroughMethods,
	createThroughFactory,
	pureMapping,
	convertCopyMutableFields,
	noStaleAggregateReuse,
	cqrsQueryReadOnly,
	transportThinAdapter,
	portNoLifecycleMethods,
	rpcThroughClient,
	noWrapperForAdoptedContracts,
	onePortPerAuthority,
	oopsAtOrigin,
	noPIIInLogsOrOops,
	useCtxAndLoggingError,
	noLogAndReturn,
	tableOwner,
	tableOwnerExclusive,
	databaseMatchesAdapter,
	sqlCrossOwner,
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
	staleDeps,
	readmePointers,
}

// All returns every registered rule in catalog order.
func All() []Rule {
	return append([]Rule(nil), registry...)
}

// Lookup returns the registered rule whose ID is id.
func Lookup(id string) (Rule, bool) {
	return Find(registry, id)
}

// Find returns the rule in rules whose ID is id.
func Find(rules []Rule, id string) (Rule, bool) {
	i := slices.IndexFunc(rules, func(r Rule) bool { return r.ID == id })
	if i < 0 {
		return Rule{}, false
	}
	return rules[i], true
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

// Select returns the rules matched by comma-separated rule IDs or group/* patterns (an empty selector selects all) and the items that match none.
func Select(selector string) ([]Rule, []string) {
	if strings.TrimSpace(selector) == "" {
		return append([]Rule(nil), registry...), nil
	}
	var (
		out     []Rule
		unknown []string
		picked  = map[string]bool{}
	)
	for _, item := range strings.Split(selector, ",") {
		item = strings.TrimSpace(item)
		matched := matchSelector(registry, item)
		if len(matched) == 0 {
			unknown = append(unknown, item)
		}
		for _, r := range matched {
			if !picked[r.ID] {
				picked[r.ID] = true
				out = append(out, r)
			}
		}
	}
	return out, unknown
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
