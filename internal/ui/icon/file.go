package icon

import (
	"path"
	"strings"
)

// Kinds of files.
const (
	Code     = '\uf40d'     // oct-file_code
	Text     = '\uf4a5'     // oct-file
	Settings = '\uf423'     // oct-gear
	Markdown = '\uf48a'     // oct-markdown
	Package  = '\uf487'     // oct-package
	C        = '\U000f0671' // md-language_c
	Rust     = '\ue7a8'     // dev-rust
	Zig      = '\ue6a9'     // seti-zig
	Haskell  = '\ue61f'     // seti-haskell
	Script   = '\ue628'     // seti-typescript
)

var byEnding = map[string]rune{
	".c": C, ".h": C, ".rs": Rust, ".zig": Zig, ".hs": Haskell, ".ts": Script, ".tsx": Script,
	".md": Markdown, ".yml": Settings, ".yaml": Settings, ".toml": Settings, ".json": Settings, ".mk": Settings,
	".cairo": Code, ".lean": Code, ".go": Code, ".py": Code, ".js": Code, ".sh": Terminal,
	".lock": Lock, ".sum": Lock,
}

// File is the icon for what a file holds, by its name.
func File(name string) rune {
	base := strings.ToLower(path.Base(name))
	switch base {
	case "makefile", "dockerfile", ".gitignore":
		return Settings
	case "license", "security", "codeowners":
		return Law
	}
	if r := byEnding[path.Ext(base)]; r != 0 {
		return r
	}
	return Text
}
