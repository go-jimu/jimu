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
// Templates see the data of package create: .Module, .Name and .Jimu.
package skeleton
