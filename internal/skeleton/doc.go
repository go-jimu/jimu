// Package skeleton embeds the layers new and add render a service from.
//
// A layer is one top-level directory of FS, laid out as package render
// describes: files/ holds the files it creates, slots/ the text it adds to
// slots that earlier layers' files open. Base is connect, MySQL and the
// in-memory Domain Event dispatcher, with no bounded context and no local
// proto; it opens these slots:
//
//   - go.require: require lines in go.mod.
//   - main.import, main.option, main.module: imports, Option fields and Fx
//     modules in cmd/server/main.go; a module lands before pkg.Lifecycle.
//   - defaults: sections in configs/server/defaults.yml.
//   - schema: tables in migrations/mysql/schema.sql, each opening with a
//     blank line and its "-- Owner:" comment.
//
// Capabilities is the registry of the optional layers new --with chooses:
// outbox, idempotency, messaging (which implies outbox) and tasks. Each
// creates its package under internal/pkg (outbox, idempotency, messagebus,
// task) with its tests and fills every slot it needs; a capability not
// chosen leaves no trace. Resolve adds implied capabilities and puts them in
// registry order, which is the order of their slot text. Adding a
// capability means a layer directory, its entry in Capabilities, its name
// in the embed directive of FS, and a golden file per new combination.
//
// add capability brings a capability layer to a service that exists: it
// renders the layer's files and each of its slots by name (Slot), and finds
// the capability in a service by Capability.Package. A capability layer
// holds two templates for it outside files/ and slots/: Guide, how a
// bounded context uses the capability, which sees .Module, the context's
// .Name and its directory .Dir; and CapabilityPatch, in a layer with
// tables, the Intent, Compatibility and Reversal header of the patch that
// creates them.
//
// The base also carries the schema checks every service runs in make
// integration (internal/pkg/database/mysqltest): the patches added since the
// merge-base rebuild schema.sql, and information_schema shows only the
// allowed physical properties.
//
// CodeOwners is the layer new adds with --owner: .github/CODEOWNERS naming
// .Owner for jimu.lint.json, the Makefile, .github/ and migrations/.
//
// Base, the capability layers and CodeOwners see the data of package
// create: .Module, .Name, .Jimu and .Owner.
//
// The context layers are what add renders, apart from base, with the data of
// package add; they only create files, with paths under [[.Name]], and fill
// no slots: Context (domain, application, query, infrastructure, the
// transport's error mapping and <name>.go), then ContextLocal (the private
// proto and a handler serving it) or ContextExternal (a handler with every
// method of an external contract), and Buf (buf.yaml and buf.gen.yaml, each
// only when the service has none). Table is the CREATE TABLE add appends to
// schema.sql and writes, under the header Patch renders, into a new patch;
// add edits main.go itself.
package skeleton
