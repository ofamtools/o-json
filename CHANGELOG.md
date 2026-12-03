# Changelog

## Unreleased

### Fixed

- The `?` help window moves and scrolls: `j`/`k`, `g g`/`G`, `ctrl+d`/`ctrl+u`, `ctrl+f`/`ctrl+b`, `ctrl+e`/`ctrl+y` and the arrow, page and home/end keys. The window is now an Ochazuke `table.Model`, which owns its cursor, scroll window and filter; before, o-json moved a number of its own on a table node the library drew with a fixed offset (and, from Ochazuke v1.17, a cached view), so nothing moved.

### Added

- `/` filters the help window (the library's filter trait rows: `/`, `n`/`N`, `ctrl+x`); typing happens in the new `help-filter` mode, where `enter` keeps the filter and `esc` clears it.
- The help window's footer lists the keys that work in it, from the bindings, in place of a fixed hint. `help.hints: false` turns the footer off.
- `when` guards in `bindings.json` can read settings (`settings.<key>`), so the library's `keys.slash` setting applies.

### Changed

- Requires Ochazuke v1.31.0 (was v1.1.0) and oden v1.1.0 (was v1.0.0).
- Ochazuke's standard motions now include `ctrl+e`/`ctrl+y` (viewport scroll). o-json leaves them out of normal mode, where `ctrl+e` stays `edit.toggle` and the views do not scroll by line yet; the help window has them.

## v1.4.1

### Fixed

- The version string is now set at build time (`-X main.Version=`); released binaries no longer print `2.0.0-next`. A plain `go build` reports the VCS revision or `dev`.

## v1.4.0

### Added

- JSON found inside any text: when the input is not JSON or JSONL, o-json scans it for JSON values and lists each one. `input.extract` (`auto`, `always`, `off`) controls it, and `--format embedded` / `--from embedded` forces it. A bracket glued to an identifier, `)` or `]` (`A["x"]`, `list[0]`) is never treated as JSON.
- `--clipboard` on the app and on every subcommand, reading the clipboard in place of FILE.
- Documents pane (top left, above Structure): lists the documents of a buffer, each JSONL record, and JSON and Markdown held in strings as children. Verbs `document.next`, `document.prev`, `document.show`, `document.open`, `document.yank-source`, `buffer.open-document`, `documents.toggle`. Settings `documents.pane`, `documents.focus`, `documents.height`, `documents.tree`, `documents.scope`, `documents.skipEmpty`, `documents.label`, `documents.icons`, `documents.tones`, `documents.views`, `documents.save`.
- `documents.save` `new` (default) saves a buffer extracted from text as a new JSON file; `splice` writes edited documents back into the original text.
- Nested types: JSON and Markdown in string values are detected, with badges and an inline preview of a JSON string's children (`nested.json`, `nested.markdown`, `nested.depth`, `nested.maxBytes`, `nested.badges`, `nested.inline`).
- `e` (`value.expand`) expands a string holding JSON into its value as an undoable step; the jq export shows it as `fromjson`.
- View 6, the Markdown view, with outline, link, heading and code-block keys. Selecting a Markdown document opens it there; `documents.views: {}` turns that off.
- `o-json documents` subcommand (`--format text|json|jsonl`, `--values`, `--nested=false`, `--extract auto|always|off`) and `o-json query --from`.
- `pane.focus {pane}` focuses `documents`, `structure` or `data` by name (`g D` for Documents).
- `facts.embedded` and `facts.pane` (with `facts.active`) for `when` guards in `bindings.json`.

### Changed

- `buffer.paste` (`g p`) is the clipboard-as-new-buffer verb and lists the documents in it; `viewer.paste` is kept as an alias for one release.
- `tab` and `shift+tab` cycle the panes in the order they are drawn (Documents, data, Structure); split windows now join the cycle and `shift+tab` goes back.
- Focus is tracked by node, not by pane number.
- `space` and `v` outside their own pane no longer print a hint on the key; the palette and the CLI still explain why they do nothing.
