// Package integrations holds the guard plugins for agents that Agent Protocol
// Kit does not cover, so ytif init can write them.
package integrations

import _ "embed"

var (
	//go:embed opencode/ytif-guard.ts
	OpenCode string
	//go:embed kilo/ytif-guard.ts
	Kilo string
)
