---
title: "Quick start"
description: "Fetch your first record with mojang."
weight: 30
---

Once `mojang` is on your `PATH`, fetch a page. The argument is the path
of the page on mojang.com (everything after the host), or a full URL:

```bash
mojang page <path>
```

By default you get an aligned table. Ask for JSON when you want to pipe it:

```bash
$ mojang page <path> -o json
[
  {
    "id": "<path>",
    "url": "https://mojang.com/<path>",
    "title": "<path>",
    "body": "..."
  }
]
```

## Shape the output

The same flags work on every command:

```bash
mojang page <path> --fields id,url        # keep only these columns
mojang page <path> --template '{{.Body}}' # just the body text
mojang page <path> -o jsonl | jq .url     # one object per line, into jq
```

`-o` takes `table`, `markdown`, `list`, `json`, `jsonl`, `csv`, `tsv`, `url`, or
`raw`. Left to `auto`, it prints a table to a terminal and JSONL into a pipe, so
the same command reads well by hand and parses cleanly downstream. See
[output formats](/reference/output/) for the full contract.

## Follow the links

`links` lists the pages a page links to, and each one is a path you can fetch in
turn:

```bash
mojang links <path> -n 10                 # the first ten links
mojang links <path> -o url                # just the URLs
mojang links <path> -o url | head -3 | xargs -n1 mojang page
```

## Search for a page

`search` takes a free-text query and returns matching pages as stubs, each a path
you can fetch in turn:

```bash
mojang search <query>                     # matching pages
mojang search <query> -n 5 -o url         # the first five, as URLs
```

## Serve it instead

The same operations are available over HTTP and to agents over MCP:

```bash
mojang serve --addr :7777 &
curl -s 'localhost:7777/v1/page/<path>'          # NDJSON, one record per line
mojang mcp                                # MCP over stdio: page, links, search
```

## What to build next

This scaffold ships one example type, `page`, wired end to end so the whole
chain works today. To make it really about mojang, model the records you
care about in `mojang/` and declare their operations in
`mojang/domain.go`. Each one you add shows up as a command here, a route
under `serve`, and a tool under `mcp`, with no extra wiring. The
[guides](/guides/) cover the common jobs.
