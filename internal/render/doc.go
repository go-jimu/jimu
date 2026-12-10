// Package render turns skeleton layers into files.
//
// A layer is a directory of the skeleton file system:
//
//	<layer>/files/<path>.tmpl  a file the layer creates at <path>
//	<layer>/slots/<slot>.tmpl  text the layer adds to <slot>
//
// Every file is a text/template with [[ and ]] as delimiters, so the
// ${{ }} of workflow files and Go composite literals pass through as text;
// the output path is a template too. A template opens a slot with
// [[slot "name"]], which expands to every chosen layer's text for that slot
// in layer order. Rendering fails when a layer fills a slot no template
// opens, when two layers create one path, or when a .go file is not valid
// Go; .go files come out gofmt-formatted. Files renders one layer's files
// without slots, for a layer a command adds to a service that exists. Text
// renders one template outside any layer's files, such as a statement a
// command appends to a file.
package render
