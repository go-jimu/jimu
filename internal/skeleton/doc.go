// Package skeleton embeds the layers new and add render a service from.
//
// A layer is one top-level directory of FS, laid out as package render
// describes: files/ holds the files it creates, slots/ the text it adds to
// slots that earlier layers' files open. Base is connect, the database and
// the in-memory Domain Event dispatcher, with no bounded context and no local
// proto; it opens these slots:
//
//   - go.require: require lines in go.mod.
//   - main.import, main.option, main.module: imports, Option fields and Fx
//     modules in cmd/server/main.go; a module lands before runtime.Lifecycle.
//   - defaults: sections in configs/server/defaults.yml.
//   - schema: tables in migrations/<database>/schema.sql, each opening with a
//     blank line and its "-- Owner:" comment.
//
// A service has one transactional database, a name of project.Databases, which is the
// variant render takes: a layer keeps the files and slot text both databases
// share in files/ and slots/, and the rest in mysql/ and postgresql/, each
// laid out as the layer is. The line between them is go-jimu/template's
// scripts/variants.sh: a path bound to the database there has a copy per
// database here, whole even when it differs by one line, and every other path
// is shared. No template names the database. The files that open slots are
// bound, so each database's copy opens the same slots. Database checks a
// database name; the empty name is MySQL.
//
// Capabilities is the registry of the optional layers new --with chooses:
// outbox, idempotency, messaging (which implies outbox) and tasks. Each
// creates its package under internal/pkg/runtime (outbox, idempotency, messagebus,
// task) with its tests and fills every slot it needs; a capability not
// chosen leaves no trace. Resolve adds implied capabilities and puts them in
// registry order, which is the order of their slot text. Adding a
// capability means a layer directory, its entry in Capabilities, its name
// in the embed directive of FS, and a golden file per new combination.
//
// add capability brings a capability layer to a service that exists: it
// renders the layer's files and each of its slots by name on the service's
// database (Slot), and finds
// the capability in a service by Capability.Package. A capability layer
// holds two templates for it outside files/ and slots/: Guide, how a
// bounded context uses the capability, which sees .Module, the context's
// .Name and its directory .Dir; and CapabilityPatch, in a layer with
// tables, the Intent, Compatibility and Reversal header of the patch that
// creates them.
//
// The base also carries the schema checks every service runs in make
// integration (internal/pkg/runtime/database/mysqltest or postgrestest): the patches
// added since the merge-base rebuild schema.sql, and the database's catalog
// shows only the allowed physical properties.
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
// only when the service has none). Table is the CREATE TABLE of a
// database that add appends to schema.sql and writes, under the header Patch
// renders, into a new patch; add edits main.go itself. On PostgreSQL the
// context's table name is quoted, since a context name such as order is a
// reserved word.
package skeleton
