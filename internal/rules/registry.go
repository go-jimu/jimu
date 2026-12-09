package rules

import (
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
	noGenericPackageNames,
	forbiddenDeps,
	noProdImportTestPkgs,
	noRawDBInBusiness,
	appTransactorOnly,
	publisherPlacement,
	noExecInfoInDomain,
	uuidV7Only,
	cqrsQueryReadOnly,
	transportThinAdapter,
	noORMAutosync,
	useCtxAndLoggingError,
	eventJSONTags,
	snapshotJSONTags,
	quotedColumnTag,
	doHasTableName,
	noInfraTagsInDomain,
	noValidateTagsOutsideDomain,
	handlerNameUnique,
	scopeUnique,
	consumerUnique,
	kindUniqueAndPeriodic,
	noGoOrInitInBusiness,
	layoutAndOwner,
	namingAndComments,
	prohibitedTypesAndDDL,
	columnsByTableRole,
	tableOwnerExclusive,
	doDDLAndCapabilitySync,
	capabilityAndTopicsSync,
	timeoutBudgets,
	protoLayout,
	contractBreaking,
	publicNoSecretFields,
	readmePointers,
	noNestedWithin,
	singleAggregatePerWithin,
	noBackgroundCtxInWithin,
	noExternalIOInWithin,
	dispatchInsideTx,
	markDoneTail,
	contextModuleShape,
	handlersBoundInModule,
	lastInFxOptions,
	handlerSingleDelegation,
	aggregateMutateViaMethods,
	noLiteralAggregateNew,
	pureMapping,
	noStaleAggregateReuse,
	convertCopyMutableFields,
	portNoLifecycleMethods,
	outcomeUnknownBeforeCancel,
	interfaceCompileAssertion,
	noWrapperForAdoptedContracts,
	eventValidateReceiver,
	publishPureTranslation,
	fingerprintNoSecret,
	middlewareOrder,
	retryPredicateSafety,
	fsmContractRules,
	oopsNoDoubleWrap,
	noPIIInLogsOrOops,
	noLogAndReturn,
	connectServerHardening,
	noLogFullOption,
	sqlQueryShape,
	retractedDeps,
}

// All returns every registered rule in catalog order.
func All() []Rule {
	return append([]Rule(nil), registry...)
}

// Lookup returns the registered rule with the given ID.
func Lookup(id string) (Rule, bool) {
	for _, r := range registry {
		if r.ID == id {
			return r, true
		}
	}
	return Rule{}, false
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

// Select returns the rules matched by comma-separated rule IDs or group/* patterns; an empty selector selects all.
func Select(selector string) ([]Rule, []string) {
	if strings.TrimSpace(selector) == "" {
		return All(), nil
	}
	var (
		out     []Rule
		unknown []string
		picked  = map[string]bool{}
	)
	for _, item := range strings.Split(selector, ",") {
		item = strings.TrimSpace(item)
		matched := matchSelector(item)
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

func matchSelector(item string) []Rule {
	if group, ok := strings.CutSuffix(item, "/*"); ok {
		return InGroup(group)
	}
	if r, ok := Lookup(item); ok {
		return []Rule{r}
	}
	return nil
}
