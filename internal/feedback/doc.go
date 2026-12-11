// Package feedback renders the guide jimu feedback prints: how to send a
// problem, a question, an idea or praise to go-jimu/jimu as a GitHub issue.
//
// jimu sends nothing itself. Guide returns, for one Kind, the issue's title
// format, its body and the Markdown guide that tells the caller, mostly an
// agent, to agree the issue with the person it works for, keep the service
// private, search for an existing issue, and create one with gh. The body's
// sections depend on the Kind; its Environment section is filled in from
// Read: the jimu version go.mod requires or the running one, the Go version
// and platform, and in a service the components version and the
// capabilities whose package exists. The module path is left out.
package feedback
