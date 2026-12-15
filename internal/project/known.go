package project

import (
	"path"
	"strings"
)

// Category is a dependency category that import policies refer to.
type Category string

// Dependency categories, assigned by the known-package index.
const (
	CatHTTP              Category = "net/http"
	CatLog               Category = "standard logging"
	CatSQL               Category = "database/sql"
	CatDatabase          Category = "database driver or ORM"
	CatDriver            Category = "database driver"
	CatContrib           Category = "go-jimu/contrib adapter"
	CatKafka             Category = "Kafka client"
	CatTaskQueue         Category = "task queue"
	CatCache             Category = "cache client"
	CatBroker            Category = "message broker client"
	CatConnect           Category = "connect"
	CatRPC               Category = "RPC or protobuf runtime"
	CatDI                Category = "dependency injection"
	CatOTel              Category = "OpenTelemetry"
	CatComponentsRuntime Category = "go-jimu/components runtime"
	CatTestSupport       Category = "test support"
	CatTestLibrary       Category = "test library"
	CatRetired           Category = "retired module"
)

// Capability is a feature a service opts into by using its components package or artifacts.
type Capability string

// Capabilities detected from the known-package index.
const (
	CapTransaction Capability = "transaction"
	CapEvent       Capability = "event"
	CapOutbox      Capability = "outbox"
	CapIdempotency Capability = "idempotency"
	CapInbox       Capability = "inbox"
	CapMessaging   Capability = "messaging"
	CapTasks       Capability = "tasks"
	CapRetry       Capability = "retry"
	CapFSM         Capability = "fsm"
	CapLifecycle   Capability = "lifecycle"
	CapXorm        Capability = "xorm"
)

// Capabilities detected from artifacts rather than imports: CapMySQL and CapPostgreSQL name the service's database (Model.Database).
const (
	CapSchema         Capability = "schema"
	CapMySQL          Capability = "MySQL"
	CapPostgreSQL     Capability = "PostgreSQL"
	CapLocalContracts Capability = "local contracts"
)

// Symbol is a qualified package-level identifier rules refer to; a method's Name is "Type.Method".
type Symbol struct {
	Path string
	Name string
}

const (
	components = "github.com/go-jimu/components"
	contrib    = "github.com/go-jimu/contrib"
	oops       = "github.com/samber/oops"
	fx         = "go.uber.org/fx"
)

type knownPackages struct {
	category Category
	prefixes []string
}

var categoryIndex = []knownPackages{
	{CatHTTP, []string{"net/http"}},
	{CatLog, []string{"log"}},
	{CatSQL, []string{"database/sql"}},
	{CatDatabase, []string{"xorm.io/", "gorm.io/", "github.com/jmoiron/sqlx", "github.com/huandu/go-sqlbuilder", "github.com/XSAM/otelsql", "github.com/go-sql-driver/mysql", "github.com/jackc/pgx", "github.com/lib/pq", "github.com/ClickHouse/clickhouse-go"}},
	{CatDriver, []string{"github.com/go-sql-driver/mysql", "github.com/jackc/pgx/v5/stdlib", "github.com/lib/pq"}},
	{CatContrib, []string{contrib}},
	{CatKafka, []string{"github.com/twmb/franz-go", "github.com/segmentio/kafka-go", "github.com/IBM/sarama", "github.com/Shopify/sarama", "github.com/confluentinc/confluent-kafka-go", contrib + "/message/kafka"}},
	{CatTaskQueue, []string{"github.com/hibiken/asynq", contrib + "/task/asynq"}},
	{CatCache, []string{"github.com/redis/go-redis", "github.com/go-redis/redis", "github.com/gomodule/redigo"}},
	{CatBroker, []string{"github.com/nats-io/", "github.com/rabbitmq/amqp091-go", "github.com/streadway/amqp"}},
	{CatConnect, []string{"connectrpc.com/"}},
	{CatRPC, []string{"google.golang.org/grpc", "google.golang.org/protobuf", "github.com/golang/protobuf", "net/rpc"}},
	{CatDI, []string{"go.uber.org/fx", "go.uber.org/dig", "github.com/google/wire"}},
	{CatOTel, []string{"go.opentelemetry.io/"}},
	{CatTestLibrary, []string{"testing", "github.com/stretchr/testify", "go.uber.org/mock", "github.com/golang/mock", "github.com/DATA-DOG/go-sqlmock", "github.com/alicebob/miniredis", "github.com/testcontainers/testcontainers-go", "go.uber.org/goleak"}},
}

var componentsValuePackages = map[string]bool{
	components:                 true,
	components + "/event":      true,
	components + "/fsm":        true,
	components + "/validation": true,
}

var retired = map[string]string{
	"github.com/pkg/errors":          "github.com/samber/oops",
	"github.com/golang/protobuf":     "google.golang.org/protobuf",
	"github.com/bufbuild/connect-go": "connectrpc.com/connect",
	"github.com/satori/go.uuid":      "github.com/google/uuid",
}

var capabilityIndex = []struct {
	capability Capability
	prefixes   []string
}{
	{CapTransaction, []string{components + "/transaction"}},
	{CapEvent, []string{components + "/event"}},
	{CapOutbox, []string{components + "/event/outbox"}},
	{CapIdempotency, []string{components + "/idempotency"}},
	{CapInbox, []string{components + "/message/inbox"}},
	{CapMessaging, []string{components + "/message"}},
	{CapTasks, []string{components + "/task"}},
	{CapRetry, []string{components + "/retry"}},
	{CapFSM, []string{components + "/fsm"}},
	{CapLifecycle, []string{components + "/lifecycle"}},
	{CapXorm, []string{"xorm.io/xorm", contrib + "/transaction/xorm"}},
}

var symbolIndex = map[string]Symbol{
	"transaction.Transactor":                {components + "/transaction", "Transactor"},
	"transaction.Manager":                   {components + "/transaction", "Manager"},
	"transaction.Detach":                    {components + "/transaction", "Detach"},
	"event.Event":                           {components + "/event", "Event"},
	"message.Message":                       {components + "/message", "Message"},
	"task.Task":                             {components + "/task", "Task"},
	"outbox.Bind":                           {components + "/event/outbox", "Bind"},
	"outbox.MarkDone":                       {components + "/event/outbox", "MarkDone"},
	"publish.Bind":                          {components + "/event/outbox/publish", "Bind"},
	"idempotency.Do":                        {components + "/idempotency", "Do"},
	"idempotency.DoWithin":                  {components + "/idempotency", "DoWithin"},
	"idempotency.Fingerprint":               {components + "/idempotency", "Fingerprint"},
	"idempotency.Request":                   {components + "/idempotency", "Request"},
	"inbox.Inbox":                           {components + "/message/inbox", "Inbox"},
	"message.Publisher":                     {components + "/message", "Publisher"},
	"message.Bind":                          {components + "/message", "Bind"},
	"message.WithKind":                      {components + "/message", "WithKind"},
	"message.Chain":                         {components + "/message", "Chain"},
	"task.Definition":                       {components + "/task", "Definition"},
	"task.Enqueuer":                         {components + "/task", "Enqueuer"},
	"task.NewPeriodic":                      {components + "/task", "NewPeriodic"},
	"task.ExecutionInfoFromContext":         {components + "/task", "ExecutionInfoFromContext"},
	"task.Chain":                            {components + "/task", "Chain"},
	"retry.Do":                              {components + "/retry", "Do"},
	"retry.DoValue":                         {components + "/retry", "DoValue"},
	"sweep.Each":                            {components + "/sweep", "Each"},
	"fsm.MustFreeze":                        {components + "/fsm", "MustFreeze"},
	"jimuxorm.DB":                           {contrib + "/transaction/xorm", "DB"},
	"jimumysql.DB":                          {contrib + "/transaction/mysql", "DB"},
	"jimupgx.DB":                            {contrib + "/transaction/pgx", "DB"},
	"transaction.Transactor.Within":         {components + "/transaction", "Transactor.Within"},
	"transaction.Manager.Within":            {components + "/transaction", "Manager.Within"},
	"transaction.Manager.WithinOrJoin":      {components + "/transaction", "Manager.WithinOrJoin"},
	"transaction.ErrOutcomeUnknown":         {components + "/transaction", "ErrOutcomeUnknown"},
	"idempotency.Guard.Execute":             {components + "/idempotency", "Guard.Execute"},
	"idempotency.Guard.ExecuteWithin":       {components + "/idempotency", "Guard.ExecuteWithin"},
	"idempotency.ErrOutcomeUnknown":         {components + "/idempotency", "ErrOutcomeUnknown"},
	"inbox.Inbox.Within":                    {components + "/message/inbox", "Inbox.Within"},
	"inbox.Inbox.JoinTx":                    {components + "/message/inbox", "Inbox.JoinTx"},
	"event.Dispatcher.Dispatch":             {components + "/event", "Dispatcher.Dispatch"},
	"event.Dispatcher.DispatchAll":          {components + "/event", "Dispatcher.DispatchAll"},
	"event.Events":                          {components + "/event", "Events"},
	"event.Events.Add":                      {components + "/event", "Events.Add"},
	"event.Events.Drain":                    {components + "/event", "Events.Drain"},
	"event.Collection":                      {components + "/event", "Collection"},
	"event.Collection.Add":                  {components + "/event", "Collection.Add"},
	"event.Collection.Drain":                {components + "/event", "Collection.Drain"},
	"event.Bind":                            {components + "/event", "Bind"},
	"publish.Outgoing":                      {components + "/event/outbox/publish", "Outgoing"},
	"message.Publisher.Publish":             {components + "/message", "Publisher.Publish"},
	"message.Logging":                       {components + "/message", "Logging"},
	"message.Observing":                     {components + "/message", "Observing"},
	"message.WithMiddleware":                {components + "/message", "WithMiddleware"},
	"task.Enqueuer.Enqueue":                 {components + "/task", "Enqueuer.Enqueue"},
	"task.ChainFunc":                        {components + "/task", "ChainFunc"},
	"task.Logging":                          {components + "/task", "Logging"},
	"task.Observing":                        {components + "/task", "Observing"},
	"task.Recover":                          {components + "/task", "Recover"},
	"task.WithMiddleware":                   {components + "/task", "WithMiddleware"},
	"retry.WithIf":                          {components + "/retry", "WithIf"},
	"retry.WithErrors":                      {components + "/retry", "WithErrors"},
	"fsm.StateLabel":                        {components + "/fsm", "StateLabel"},
	"fsm.StateMachine.AddTransition":        {components + "/fsm", "StateMachine.AddTransition"},
	"fsm.StateMachine.RegisterStateBuilder": {components + "/fsm", "StateMachine.RegisterStateBuilder"},
	"logging.Error":                         {components + "/logging", "Error"},
	"oops.Wrap":                             {oops, "Wrap"},
	"oops.Wrapf":                            {oops, "Wrapf"},
	"oops.OopsErrorBuilder.Wrap":            {oops, "OopsErrorBuilder.Wrap"},
	"oops.OopsErrorBuilder.Wrapf":           {oops, "OopsErrorBuilder.Wrapf"},
	"otelconnect.NewServerInterceptor":      {"connectrpc.com/otelconnect", "NewServerInterceptor"},
	"fx.Module":                             {fx, "Module"},
	"fx.Provide":                            {fx, "Provide"},
	"fx.Invoke":                             {fx, "Invoke"},
	"outboxxorm.Store":                      {contrib + "/event/outbox/xorm", "Store"},
	"outboxxorm.Store.CreateTable":          {contrib + "/event/outbox/xorm", "Store.CreateTable"},
	"idempotencyxorm.Store":                 {contrib + "/idempotency/xorm", "Store"},
	"idempotencyxorm.Store.CreateTable":     {contrib + "/idempotency/xorm", "Store.CreateTable"},
	"inboxxorm.Store":                       {contrib + "/message/inbox/xorm", "Store"},
	"inboxxorm.Store.CreateTable":           {contrib + "/message/inbox/xorm", "Store.CreateTable"},
	"outboxmysql.Store":                     {contrib + "/event/outbox/mysql", "Store"},
	"outboxmysql.Store.CreateTable":         {contrib + "/event/outbox/mysql", "Store.CreateTable"},
	"idempotencymysql.Store":                {contrib + "/idempotency/mysql", "Store"},
	"idempotencymysql.Store.CreateTable":    {contrib + "/idempotency/mysql", "Store.CreateTable"},
	"inboxmysql.Store":                      {contrib + "/message/inbox/mysql", "Store"},
	"inboxmysql.Store.CreateTable":          {contrib + "/message/inbox/mysql", "Store.CreateTable"},
	"outboxpgx.Store":                       {contrib + "/event/outbox/pgx", "Store"},
	"outboxpgx.Store.CreateTable":           {contrib + "/event/outbox/pgx", "Store.CreateTable"},
	"idempotencypgx.Store":                  {contrib + "/idempotency/pgx", "Store"},
	"idempotencypgx.Store.CreateTable":      {contrib + "/idempotency/pgx", "Store.CreateTable"},
	"inboxpgx.Store":                        {contrib + "/message/inbox/pgx", "Store"},
	"inboxpgx.Store.CreateTable":            {contrib + "/message/inbox/pgx", "Store.CreateTable"},
	"event.Dispatcher":                      {components + "/event", "Dispatcher"},
	"outbox.NewHandler":                     {components + "/event/outbox", "NewHandler"},
	"idempotency.Guard":                     {components + "/idempotency", "Guard"},
	"inbox.Inbox.Middleware":                {components + "/message/inbox", "Inbox.Middleware"},
	"task.New":                              {components + "/task", "New"},
	"task.NewJSON":                          {components + "/task", "NewJSON"},
	"task.NewProto":                         {components + "/task", "NewProto"},
	"task.NewEncoded":                       {components + "/task", "NewEncoded"},
	"task.SchemaRegistry.New":               {components + "/task", "SchemaRegistry.New"},
	"task.SchemaRegistry.NewJSON":           {components + "/task", "SchemaRegistry.NewJSON"},
	"task.SchemaRegistry.NewProto":          {components + "/task", "SchemaRegistry.NewProto"},
	"task.WithID":                           {components + "/task", "WithID"},
	"task.WithProcessAt":                    {components + "/task", "WithProcessAt"},
	"task.WithDeadline":                     {components + "/task", "WithDeadline"},
	"uuid.New":                              {"github.com/google/uuid", "New"},
	"uuid.NewString":                        {"github.com/google/uuid", "NewString"},
	"xorm.Engine":                           {"xorm.io/xorm", "Engine"},
	"xorm.Engine.Sync":                      {"xorm.io/xorm", "Engine.Sync"},
	"xorm.Engine.Sync2":                     {"xorm.io/xorm", "Engine.Sync2"},
	"xorm.Engine.SyncWithOptions":           {"xorm.io/xorm", "Engine.SyncWithOptions"},
	"xorm.Engine.CreateTables":              {"xorm.io/xorm", "Engine.CreateTables"},
	"xorm.Session.Sync":                     {"xorm.io/xorm", "Session.Sync"},
	"xorm.Session.Sync2":                    {"xorm.io/xorm", "Session.Sync2"},
	"xorm.Session.SyncWithOptions":          {"xorm.io/xorm", "Session.SyncWithOptions"},
	"xorm.Session.CreateTable":              {"xorm.io/xorm", "Session.CreateTable"},
	"sql.DB":                                {"database/sql", "DB"},
	"sql.Conn":                              {"database/sql", "Conn"},
	"sql.Tx":                                {"database/sql", "Tx"},
	"sql.Open":                              {"database/sql", "Open"},
	"sql.OpenDB":                            {"database/sql", "OpenDB"},
	"otelsql.Open":                          {"github.com/XSAM/otelsql", "Open"},
	"otelsql.OpenDB":                        {"github.com/XSAM/otelsql", "OpenDB"},
	"pgxpool.Pool":                          {"github.com/jackc/pgx/v5/pgxpool", "Pool"},
	"pgx.Conn":                              {"github.com/jackc/pgx/v5", "Conn"},
	"pgx.Connect":                           {"github.com/jackc/pgx/v5", "Connect"},
	"pgx.ConnectConfig":                     {"github.com/jackc/pgx/v5", "ConnectConfig"},
	"event.Handler":                         {components + "/event", "Handler"},
	"outbox.Handler":                        {components + "/event/outbox", "Handler"},
	"message.Handler":                       {components + "/message", "Handler"},
	"task.Handler":                          {components + "/task", "Handler"},
	"loader.Load":                           {components + "/config/loader", "Load"},
	"lifecycle.Service":                     {components + "/lifecycle", "Service"},
	"lifecycle.Runner":                      {components + "/lifecycle", "Runner"},
	"errgroup.Group.Go":                     {"golang.org/x/sync/errgroup", "Group.Go"},
	"sync.WaitGroup.Go":                     {"sync", "WaitGroup.Go"},
	"kafka.NewConsumer":                     {contrib + "/message/kafka", "NewConsumer"},
}

// Store is a contrib store whose table the service's schema carries as the store defines it.
type Store struct {
	Symbol  string
	Table   string
	Columns []string
}

var storeTables = []struct {
	alias   string
	table   string
	columns []string
}{
	{"outbox", "outbox_records", []string{
		"id", "handler", "events", "event_count", "progress", "status", "attempts", "lease_owner",
		"lease_until", "next_attempt_at", "last_error", "trace", "created_at", "updated_at",
	}},
	{"idempotency", "idempotency_records", []string{
		"scope", "idem_key", "fingerprint", "status", "response", "owner", "attempt", "lease_until",
		"created_at", "updated_at", "expires_at",
	}},
	{"inbox", "inbox_records", []string{"consumer", "message_id", "processed_at"}},
}

// storeAdapters lists the contrib adapters that implement the stores, by the suffix of their import alias.
var storeAdapters = []string{"xorm", "mysql", "pgx"}

// Stores returns the contrib stores with tables, each under the known symbol of its Store type: every adapter keeps one table of the same columns.
func Stores() []Store {
	var out []Store
	for _, adapter := range storeAdapters {
		for _, t := range storeTables {
			out = append(out, Store{Symbol: t.alias + adapter + ".Store", Table: t.table, Columns: t.columns})
		}
	}
	return out
}

// Categorize returns the dependency categories of the package at importPath.
func Categorize(importPath string) []Category {
	var cats []Category
	for _, k := range categoryIndex {
		if matchesAny(importPath, k.prefixes) {
			cats = append(cats, k.category)
		}
	}
	if strings.HasPrefix(importPath, components+"/") && !componentsValuePackages[importPath] {
		cats = append(cats, CatComponentsRuntime)
	}
	if IsTestSupport(importPath) {
		cats = append(cats, CatTestSupport)
	}
	if Replacement(importPath) != "" {
		cats = append(cats, CatRetired)
	}
	return cats
}

// Replacement returns the module that replaces a retired import path, or "" when it is not retired.
func Replacement(importPath string) string {
	for old, repl := range retired {
		if within(importPath, old) {
			return repl
		}
	}
	return ""
}

// LookupSymbol returns the known symbol registered under a name such as "transaction.Transactor".
func LookupSymbol(name string) (Symbol, bool) {
	s, ok := symbolIndex[name]
	return s, ok
}

// KnownSymbol reports whether the known-symbol index holds the symbol name of the package at path.
func KnownSymbol(path, name string) bool {
	for _, s := range symbolIndex {
		if s.Path == path && s.Name == name {
			return true
		}
	}
	return false
}

// KnownPackage reports whether the known-symbol index holds a symbol of the package at path or of a package below it.
func KnownPackage(path string) bool {
	for _, s := range symbolIndex {
		if within(s.Path, path) {
			return true
		}
	}
	return false
}

// ComponentsModule is the module path of go-jimu components, whose v1 package layout the rules read.
const ComponentsModule = components

func componentsCapability(c Capability) bool {
	for _, k := range capabilityIndex {
		if k.capability == c {
			for _, p := range k.prefixes {
				if within(p, components) {
					return true
				}
			}
		}
	}
	return false
}

func capabilitiesOf(importPath string) []Capability {
	var caps []Capability
	for _, k := range capabilityIndex {
		if matchesAny(importPath, k.prefixes) {
			caps = append(caps, k.capability)
		}
	}
	return caps
}

// IsTestSupport reports whether the package at importPath is a test support package: its directory name ends in `test`, as `ordertest` and `httptest` do; an external test package (`_test`) counts as the package it tests.
func IsTestSupport(importPath string) bool {
	base := path.Base(strings.TrimSuffix(importPath, "_test"))
	return len(base) > len("test") && strings.HasSuffix(base, "test") && base != "latest"
}

func matchesAny(importPath string, prefixes []string) bool {
	for _, p := range prefixes {
		if strings.HasSuffix(p, "/") && strings.HasPrefix(importPath, p) || within(importPath, p) {
			return true
		}
	}
	return false
}

func within(importPath, prefix string) bool {
	return importPath == prefix || strings.HasPrefix(importPath, prefix+"/")
}
