# Castle Reference Context

Cloned reference repositories for castle, following the layout of `~/.agents/context`. Clones are git-ignored; everything else here is tracked.

## Files

- `index.csv`: one row per clone with description, topics, source and date
- `indexes/<directory>.csv`: key files in each clone (`file,description,topics`)
- `repos.csv`: clone sources (`url,directory,sparse_paths,ref`); `sparse_paths` is semicolon-separated, `ref` is an optional branch or tag
- `docs.csv`: web documents (`url,filename,description`) saved as Markdown in `docs/` (tracked)
- `refresh-context`: runs both refresh scripts
- `scripts/refresh-repos`: clones missing repositories and updates existing ones from `repos.csv`
- `scripts/refresh-docs`: fetches every `docs.csv` entry with `snag`

## Finding Information

1. Read `index.csv` to pick a clone
2. Read `indexes/<directory>.csv` for the files to open
3. Search further with `rg -i "<term>" .agents/context/<directory>/`

## Adding a Source

1. Add a row to `repos.csv` (repository) or `docs.csv` (web document)
2. Run `.agents/context/refresh-context`
3. For a repository, add a row to `index.csv` and create `indexes/<directory>.csv`. For a document, add a row to `indexes/docs.csv`. Index only what helps use the code, not contributor material

## Rules

- Clones are read-only references. Do not edit or commit inside them
