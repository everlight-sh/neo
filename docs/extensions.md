# Extensions

An extension is a package that also gives Neo a command. The official ones are:

| Extension | What it adds |
|---|---|
| `web` | pages, sign-in, live updates and browser code |
| `db` | a database inside your program |
| `storage` | uploads and other files, in a folder or an S3-compatible service |

They are ordinary Neo packages with their own versions, so a program that does
not use them does not contain them.

```sh
neo init --web notes      # a web application with sign-in, stored notes and a live page
cd notes
neo dev                   # run it and rebuild on every change
neo build                 # one server program, database included
```

## Adding one

```sh
neo add db                # the version this Neo was tested with
neo add db@0.3.0          # a version that is already installed
```

`neo add` installs the extension in `~/.neo/extensions` (or `NEO_EXTENSIONS`),
adds it to the project's `neo.toml` and updates `neo.lock`:

```toml
[dependencies]
db = "0.3.0"
```

The versions, sources and hashes come with Neo, in `extensions.toml`. A bundle
that does not match its hash is not installed. After installation nothing is
fetched. A project keeps the version it lists when Neo is updated, and
`neo.lock` records the hash of its sources.

A program imports an extension like any package: `import "pkg:db"`.

## Commands

`neo NAME ARGS...` runs an extension's command, for example
`neo db verify data/db`. In a project that depends on it, the project's version
runs, and elsewhere the installed one. The first run of a version builds the
command and keeps it in Neo's cache.

An extension can also take over `neo dev` and `neo build`, and only those, in
the projects that depend on it. Naming a `.neo` file always uses Neo's own:

| Command | Without such an extension | With `web` |
|---|---|---|
| `neo dev` | rebuild and restart the program on every change | the same for the site, and refresh the browser |
| `neo build` | build the entry of `neo.toml` | build the site into `.web/build/server` |
| `neo build src/tool.neo` | build that file | build that file |

If two extensions claim one of them, Neo asks for a choice in `neo.toml`:

```toml
[commands]
dev = "web"
```

## Making one

A package becomes an extension with a `[command]` table:

```toml
[command]
name = "web"
entry = "cli/main.neo"      # an ordinary Neo program
handles = ["dev", "build"]  # optional
opt-level = 0               # optional: build the command quickly
files = ["cli", "src"]      # optional: what a bundle contains
```

The command gets its arguments as typed after `neo NAME`; for `neo dev` and
`neo build` that word comes first. `NEO_EXTENSION_ROOT` is its own directory and
`NEO_ROOT` the Neo that started it.

`neo pkg bundle DIRECTORY` packs the project with its local dependencies and
prints the entry for `extensions.toml`. To try a bundle, set `NEO_CATALOG` to a
file with that entry.
