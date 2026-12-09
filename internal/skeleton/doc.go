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
// Base and the capability layers see the data of package create: .Module,
// .Name and .Jimu.
//
// The context layers are what add renders, apart from base, with the data of
// package add; they only create files, with paths under [[.Name]], and fill
// no slots: Context (domain, application, query, infrastructure, the
// transport's error mapping and <name>.go), then ContextLocal (the private
// proto and a handler serving it) or ContextExternal (a handler with every
// method of an external contract), and Buf (buf.yaml and buf.gen.yaml, each
// only when the service has none). Table is the CREATE TABLE add appends to
// schema.sql; add edits main.go itself.
package skeleton
