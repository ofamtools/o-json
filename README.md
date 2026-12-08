# o-json

A terminal workspace for JSON and JSONL, built on Ochazuke v2. The structure
tree on the left merges every array element into one shape, and it drives
navigation, projection, relational flatten, shape flips, jq and CSV export
in the data view on the right.

```
o-json                      # editable scratch buffer [No Name]
o-json FILE                 # FILE read-only (VIEW); ctrl+e or --edit to edit
o-json new.json             # a file that does not exist yet opens empty and editable
curl -s URL | o-json        # stdin, JSON or JSONL, read-only
o-json --edit FILE          # start editable
o-json --clipboard          # the clipboard's text, JSON found anywhere in it
o-json notes.md             # text with JSON inside: each JSON value is listed
o-json --config DIR FILE    # bindings.json, themes.json, settings.json from DIR
o-json --smoke [FILE]       # scripted session without a terminal, one line per check
```

With no FILE and no piped input, o-json never errors. It opens an unnamed
scratch buffer you can type or paste into at once, and asks for a file name
only when you save. With piped stdin, keys come from the controlling
terminal (`/dev/tty`), so the interactive workspace needs one. Without a
terminal use the subcommands below.

## Workspace

The left pane is the structure tree. Each field shows its type (`string`,
`number`, `bool`, `object`, `array`, `null`, or several joined by `|`), how
often it is present, and how many items its arrays hold. A field whose type
differs between elements shows `mixed`. `j`/`k` walk it, `h`/`l` fold and
unfold, `gg` / `g G` go to the top and bottom, and `space` selects fields at
any depth for a projection or a flatten. `tab` switches between the tree and
the data view.

The right pane has these views of the focused path. Switching keeps the focus.

| key | view |
| --- | --- |
| `1` | Table: the focused array or the flattened rows. The cursor's column widens to show its full text. Filter, sort and group work on any column. |
| `2` | Nested data tree. Fold or unfold one node or the visual selection. |
| `3` | Pretty JSON or `key: value`, scrolled to the focused field. |
| `4` | Raw text with Vim editing over the whole document or the focused subtree, format/minify toggle, live validation. |
| `6` | Markdown: the focused string rendered as Markdown (see "Markdown view"). |

Inside the raw editor a digit is a Vim count, so the views there are
`alt+1` to `alt+4`, and `alt+4` (or `ctrl+t`) switches between the whole
text and the focused subtree. `=` cycles pretty, minified and as typed.
`esc` in normal mode or `tab` goes back to the tree. In the nested view `v`
selects rows and `h`/`l` then fold or unfold all of them.

Paths are always written from the document root: `$` is the root, then
`orders[0].memo`, `orders[].id` for every element, and `["odd key"]` for a
key that is not a plain name. `y p` copies the focused path, `y y` its value
as JSON. A step run on a nested array keeps the paths of everything around
it, so after `K` on `orders[].order_id` the result is at `orders.A1`.
While you type raw JSON, nothing blocks. A half-typed document shows
`incomplete JSON: line X, col Y` in the status line and the structure tree
keeps the last text that parsed.

## Transforms

Every transform is one step in an undoable pipeline over the document, with
a live preview. `u` undoes and `ctrl+r` redoes pipeline steps and raw edits
alike. Files open read-only, and the pipeline still works on them because it
never changes the file.

A step on a field inside a nested array (say `orders[].total`) runs on that
array only. It is recorded as a scope to the array, the step, and a scope
back to the whole document, and `u` takes all three back at once.

| key | step |
| --- | --- |
| `p` | project the fields selected with `space` |
| `F` | flatten to rows. The deepest selected array is the row grain, shallower fields repeat on every row, empty arrays keep their parent row (left join) unless `I` turns on inner join. Unrelated sibling arrays at one depth open a picker for the grain, or allow a cross product. A shallower unrelated array is left out. |
| `K` | array to object, keyed by the focused field |
| `E` | object to array of entries. A prompt asks for the key column's name, prefilled with `key` |
| `G` | group rows by the focused column. In the table a bare `g` does the same once the `g` prefix times out |
| `r` / `x` | rename / drop the focused column |
| `s` | sort by the focused column: ascending, again descending, again off |
| `/` | filter all columns: substring, fuzzy or regex (`ctrl+m` or `alt+m` cycles) |
| `f` | filter one field: `==`, `!=`, `>`, `<`, `~regex`, or contains |
| `J` | jq bar |

Many terminals send `ctrl+m` as `enter`. There `ctrl+m` accepts the filter,
and `alt+m` cycles its mode.

The jq bar shows the jq program equivalent to the pipeline plus the fields
selected on screen. Edit it to run real `jq` in the background. A newer
query cancels the one still running, `esc` cancels it too, the status shows
running, an error or ready, and `enter` opens a ready result as a new
buffer. Builder chips on `alt+f`, `alt+s`, `alt+l`, `alt+o` and `alt+g` add
steps on the focused field: `map(select(FIELD != null))`, `map({key:
FIELD})`, a `flatten`, `sort_by(FIELD)` and `group_by(FIELD)`. `y j` copies the jq command (with
`jq -s` for JSONL) to the clipboard.

## Buffers and splits

| key | action |
| --- | --- |
| `ctrl+n` | new scratch buffer |
| `ctrl+o` | open a file into a new buffer |
| `]b` / `[b`, `:bn` / `:bp` | next / previous buffer |
| `ctrl+6` | alternate buffer |
| `:b`, `g b` | pick a buffer |
| `:e PATH`, `:enew` | open a file, new scratch buffer |
| `ctrl+w v`, `:vs` | show a second buffer side by side |
| `ctrl+w w` / `ctrl+w q` / `ctrl+w o` | next window / close it / keep only this one |
| `ctrl+e` | make the buffer editable |
| `ctrl+s`, `:w [PATH]` | save |
| `W` | save as: pick a format, then a folder, then a file name |
| `t` / `d` (also `g t` / `g d`) | next theme / next density |
| `q`, `:q`, `:q!` | quit (`q` asks again while a buffer has unsaved edits) |

`ctrl+s` picks the format from the extension (`.csv`, `.tsv`, `.jsonl` or
`.ndjson`), else JSON. `W` always offers pretty, minified, JSONL, CSV and
TSV, then the folder picker (`ctrl+s` there takes the folder shown), then a
file name with the matching extension. The picked format wins over the
extension. With the table view showing, CSV is preselected and CSV or TSV
writes exactly the table on screen. Elsewhere CSV and TSV write the rows of
the whole result.

- A document saved as JSON with no pipeline is written as you typed it.
- A pipeline result, CSV or TSV is an export, and the buffer keeps its file
  and its unsaved state.
- An editable buffer saving its document as JSON takes the new name and is
  clean again.
- Text that does not parse is never saved.
- A read-only buffer never overwrites the file it came from, through a
  symlink or hard link either. Save it under another name or press `ctrl+e`.
- Every write goes to a temporary file beside the target and is renamed into
  place, keeping the file's mode and writing through symlinks.

Press `?` for the keys active where you are and `:` for every command.

## Input from text and the clipboard

o-json takes JSON from anywhere in a text, not only from a `.json` file. When
the input does not parse as JSON or JSONL, it scans the text for JSON values
and lists each one as a document; `o-json notes.md` or a log file therefore
opens with the objects and arrays found in it. Only text that really parses
counts, and a bracket glued to an identifier, `)` or `]` is not JSON, so
`A["x"]` and `list[0]` in code are skipped. `{}` and `[]` are skipped too
(`documents.skipEmpty`).

- `input.extract` in `settings.json` decides when the scan runs: `auto`
  (default) only when the text does not parse as JSON or JSONL, `always`
  scans even then, `off` keeps the parse error.
- `--clipboard` reads the clipboard in place of FILE, on the app and on every
  subcommand (`o-json documents --clipboard`, `o-json query --clipboard ...`).
  In the app, the `buffer.paste` verb (`viewer.paste` is kept as an alias)
  opens the clipboard text as a new buffer, listing the documents in it.
- `--format embedded` (or `--from embedded` on a subcommand) forces the scan
  for one run, like `input.extract: always`.

Show the key that runs it with `o-json binding list | grep buffer.paste`.

## Documents pane

The Documents pane sits top left, above Structure. It lists the documents of
the buffer: the whole value, every JSONL record, every JSON value found in
text, and the JSON and Markdown held in their strings as children. Each row
has an icon, a tone and a label (the first of `title`, `name`, `id`, `kind`,
`type` a document has, else its size).

- It shows when `documents.pane` says so: `auto` (default: the input was text
  with JSON found in it, or holds more than one document), `text` (only for
  found text), `always` or `off`. The `documents.toggle` verb shows or hides
  it for the session.
- It takes the focus when o-json opens (`documents.focus`, default `true`).
- `tab` and `shift+tab` cycle the panes in the order they are drawn:
  Documents, then the data view, then Structure. A second split window joins
  the cycle, and `shift+tab` goes back. `pane.focus` with `{"pane":
  "documents"}` (also `structure`, `data`) focuses one by name; `g D` does it
  for Documents.
- Moving the selection with `j`/`k` selects a document. With `documents.scope`
  `all` (default) Structure and the data view follow it; with `buffer`
  selecting opens it as its own buffer. `h`/`l` fold and unfold the children.
- `g j` / `g k` select the next and previous document, `g f` opens the
  selected document, or the JSON or Markdown string under the cursor, as a new
  buffer. `document.show {index}`, `document.yank-source` and
  `buffer.open-document` are verbs without keys.

The keys come from the binding table, so list them instead of copying them
here:

```
o-json binding list                          # every key, its command and hint
o-json binding list | grep -E 'document|pane'
```

Settings (all optional, in `settings.json`; defaults shown):

| setting | default | meaning |
| --- | --- | --- |
| `input.extract` | `auto` | `auto`, `always` or `off` (above) |
| `trail.placement` | `"header"` | Show the full location trail in the header or title, or turn it off |
| `documents.pane` | `auto` | `auto`, `text`, `always` or `off`. `off` is the opt-out |
| `documents.focus` | `true` | focus the pane on open when it is shown. `false` is the opt-out |
| `documents.height` | `auto` | pane rows, or a number |
| `documents.tree` | `true` | nested documents as children |
| `documents.scope` | `all` | `all` or `buffer`: what selecting a row does |
| `documents.skipEmpty` | `true` | skip `{}` and `[]` found in text |
| `documents.label` | `["title","name","id","kind","type"]` | keys tried for a row's label |
| `documents.icons` | `{"object":"{}","array":"[]","markdown":"¶","json":"⧉"}` | icon by kind |
| `documents.tones` | `{"object":"accent","array":"info","markdown":"success","json":"warning"}` | theme tone by kind |
| `documents.views` | `{"markdown":6}` | the view a selected document opens in, by kind (`{}` turns it off) |
| `documents.save` | `new` | `new` or `splice` (below) |

### Saving a buffer extracted from text

A buffer whose JSON was found inside text keeps the text around it. With
`documents.save` `new` (default) saving asks for a new JSON file, so the
original text is never overwritten with JSON. With `splice` saving writes each
edited document back into its place in the original text.

### Facts for your own bindings

Nodes carry read-only facts that a `when` guard in your `bindings.json` can
test: `facts.pane` (`documents`, `structure` or `data`) and `facts.active` on
every pane, and `facts.embedded` (`json`, `markdown` or empty) on the Documents
row, the data view's focused string and the Markdown view. For example,
`value.expand` is bound with `facts.embedded == "json"`. A binding for the
Documents pane uses the scope `documents`.

## Nested types

A string value that holds JSON or Markdown is detected and shown as such.

- Structure and the Nested view mark such a string with a badge, and the
  Nested view shows a JSON string's parsed children under it (inline preview).
- `e` expands the string under the cursor into its value, as a cast step in
  the pipeline: `u` undoes it. The jq bar and `y j` show it as `fromjson`.
- Documents lists them as children of the document that holds them, up to
  `nested.depth` levels, and `g f` opens one as a buffer.

| setting | default | meaning |
| --- | --- | --- |
| `nested.json` | `on` | detect JSON in strings: `on` or `off` |
| `nested.markdown` | `heuristic` | detect Markdown in strings: `heuristic` or `off` |
| `nested.depth` | `3` | levels of nested documents |
| `nested.maxBytes` | `1048576` | longest string checked |
| `nested.badges` | `true` | badges on such strings. `false` is the opt-out |
| `nested.inline` | `true` | a JSON string's parsed children in the Nested view. `false` is the opt-out |

## Markdown view

View `6` (`alt+6` in the raw editor) renders the focused string as Markdown.
Selecting a Markdown document in the Documents pane opens it there, because
`documents.views` maps `markdown` to `6`; set `documents.views` to `{}` to
keep the current view. The keys that work inside the view (outline, links,
headings, copying a code block) are the rows with the `markdown` scope:

```
o-json binding list | grep markdown
```

## Commands without a TTY

Each reads FILE, or stdin as `-`, and prints only on success. Errors go to
stderr, with exit status 1 when the input cannot be read and 2 when the
request cannot run.

```
o-json structure FILE|- [--format text|json]
o-json flatten FILE|- [--select PATH,PATH] [--field PATH]... [--grain PATH] [--inner] [--cross] [--format csv|json|table|tsv|jsonl] [--jq]
o-json query FILE|- [--compact] [--] EXPR
o-json documents FILE|- [--nested=false] [--format text|json|jsonl] [--values] [--extract auto|always|off]
```

Every command also takes `--clipboard` in place of FILE and `--from FMT` for
the input format (`o-json --help` lists them all).

`structure` prints the merged shape, one line per field:

```
$               object  1/1
  items         array   1/1  4 items
    []          object    4
      owner     object  4/4
        email   mixed   2/4  optional
```

`flatten` writes relational rows (CSV by default). Paths use `orders[].id`
or `$[].orders[].id`. `--select` takes a comma-separated list, and commas
inside a quoted key stay part of it (`--select '["x,y"],orders[].id'`).
`--field` adds one path per flag. With neither, every field is included.
`--format table` prints aligned columns in the relation's column order, with
tabs, newlines and other control characters in cells shown as escapes. When two
sibling arrays could each be the rows it stops and names them, so you pick
one with `--grain` or allow `--cross`. A deeper array wins over a
shallower unrelated one, whose column is left out. `--inner` drops parents whose array
is empty. `--jq` prints the equivalent jq program instead of the rows.

`query` runs `jq -c -- EXPR` over the input and prints each result as pretty
JSON (one line each with `--compact`). An expression that starts with a dash,
such as `-.a`, is taken as the expression unless it names a flag of the
command. Put `--` before it to be sure. No results print nothing. jq's
stderr appears only when jq fails, and ctrl+c stops it with status 130.

`documents` lists the JSON documents found in a file, stdin or the clipboard,
including the JSON and Markdown held in strings (`--nested=false` leaves them
out). `--format text` (default) prints a table of index, parent, kind, origin,
position, path and label; `json` and `jsonl` add each document's `value`.
`--values` prints only the values, one JSON value per line, whatever
`--format` says. `--extract` overrides `input.extract` for the run.
`query --from embedded` runs the jq expression over every JSON value found in
a text.

## Requirements and dependencies

- Go 1.26.
- `jq` on `PATH` for the jq bar and `query` (Homebrew: `brew install jq`).
  Everything else works without it.
- Imports are the standard library, `charm.land/bubbletea/v2`,
  `ofam.dev/ochazuke/...` (v1.31.0) and `ofam.dev/oden` (v1.1.0), all tagged
  modules with no local `replace`.

## Configuration

Settings, bindings and themes are optional JSONC files in
`$XDG_CONFIG_HOME/o-json-next` (else `~/.config/o-json-next`, or the folder
given with `--config DIR`). Without them the library defaults apply. o-json
never writes them, and a broken file shows as a note in the status line.

- `settings.json` (the Documents and nested keys are in their own sections
  above): `theme` (a preset name such as `dark` or `light`),
  `density` (`compact`, `balanced`, `spacious`), `borders` (`rounded`,
  `sharp`, `minimal`, `none`), `matchMode` (`substring`, `fuzzy`, `regex`),
  `clipboard` (`false` keeps yanks in the register), `innerJoin` and
  `help.hints` (`false` drops the key footer of the `?` window).
- `bindings.json`: Ochazuke bindings merged over the defaults, for example
  `[{"mode": "normal", "keys": ["ctrl+g"], "command": "shape.group"}]`.
  The command names are the ones `?` and `:` list. The `?` window moves with
  the library's motions (`j`/`k`, `g g`/`G`, `ctrl+d`/`ctrl+u`, `ctrl+f`/
  `ctrl+b`) and its filter trait rows (`/` filters, `enter` keeps the filter,
  `esc` clears it, `ctrl+x` clears a kept one); rebind them in modes `help`
  and `help-filter`.
- `themes.json`: an Ochazuke theme laid over the chosen preset.

## Known limitations

- Raw-view jumps look up the displayed path in the source text, so after a
  reshaping pipeline the cursor lands on the deepest span that still matches.
- In the tree pane a jq chip reads a field key holding a dot as a nested path.
- Each scoped step re-runs the pipeline for every part it adds while it is
  checked, which is noticeable only on very large documents.
- The interactive workspace needs a terminal. The subcommands do not.
