---
author: unofficial cursor go sdk
generated: 2026-05-12
---

# Repository overview: AI Book Generator (Go)

This document summarizes what this codebase is, how it is structured, and how its main parts interact. The Go module path is **`github.com/melvin/ai-book-generator-go`**. The project is an AI-assisted tool that generates multi-chapter books as Markdown files, using Firebase Genkit with an OpenAI-compatible HTTP API (typically OpenRouter).

## Purpose

- **CLI**: Given a topic and chapter count, call an LLM to produce a book **outline**, then generate each **chapter** in parallel, write `books/<sanitized_title>/` with numbered `.md` files and a `README.md` table of contents.
- **Web**: Same generation pipeline exposed over HTTP, plus listing, viewing, downloading (ZIP), and deleting books. Progress is pushed to browsers via **WebSockets**.

## Technology stack

| Layer | Choice |
|--------|--------|
| Language / toolchain | Go 1.25.1 |
| AI orchestration | [Firebase Genkit for Go](https://firebase.google.com/docs/genkit) (`github.com/firebase/genkit/go`) |
| API compatibility | `compat_oai.OpenAICompatible` + [OpenAI Go SDK](https://github.com/openai/openai-go) against configurable `baseUrl` |
| HTTP server | `net/http` (stdlib) |
| WebSockets | `github.com/gorilla/websocket` |

Genkit is initialized with the OpenAI-compatible plugin, `Provider: "openai"`, and `genkit.WithDefaultModel(cfg.DefaultModel)`. Generation uses `genkit.Generate` with `openai.ChatCompletionNewParams` (max completion tokens, temperature).

## Configuration

- **File**: `config.json` (default path; copy from `config.example.json`).
- **Fields** (all required by `config.LoadConfig`): `apiKey`, `baseUrl`, `defaultModel`.
- OpenRouter and similar endpoints expect model names in the form the provider documents; the shipped example uses `openai/google/gemini-2.5-flash` (the `openai/` prefix matches the README’s note for this Genkit + OpenAI-compat setup).

## Project layout

| Path | Role |
|------|------|
| `main.go` | Parses flags, loads config, runs CLI or web server |
| `config/config.go` | JSON config load and validation |
| `generator/book.go` | Outline + chapter prompts, parsing, concurrent chapter workers, filesystem output |
| `storage/books.go` | Scans `books/`, lists books/chapters, reads chapter and TOC content; path sanitization for IDs/filenames |
| `web/handlers/handlers.go` | REST handlers, WebSocket hub, zip download, delete |
| `web/templates/index.html` | Single-page UI shell |
| `web/static/` | CSS and JavaScript client |

## Generation pipeline (`generator` package)

1. **`initializeAIClient`** — Builds Genkit with OpenAI-compatible options (API key, base URL).
2. **`generateOutline`** — Single LLM call with a structured text format (book title + chapters with bullet topics). **`parseOutline`** parses that text; if fewer chapters are detected than requested, placeholder chapters are appended.
3. **`createBookDirectory`** — Ensures `books/` exists, then `books/<sanitizeFilename(outline.Title)>/`.
4. **Concurrent chapters** — For each outline chapter, a goroutine runs **`generateChapterWorker`**: timed context (10 minutes per chapter), **`generateChapterContent`**, then **`writeChapterToFile`** (`NN_Sanitized_Title.md`). Results aggregate via a channel; any failure causes overall error after workers finish.
5. **`generateTableOfContents`** — Writes `README.md` in the book directory with relative links to chapter files.

Constants in `generator/book.go` worth noting: `chapterTimeout` (10m), `maxTokens` (3000), `temperature` (0.6), `maxFilenameLength` (200).

The blank import `_ "github.com/firebase/genkit/go/plugins/ollama"` registers the Ollama plugin for Genkit but the active client is still configured from JSON (`baseUrl` / model); switching to Ollama would require matching configuration.

## HTTP API (web mode)

Registered in `main.go` (handlers in `web/handlers`):

| Method / path | Behavior |
|---------------|----------|
| `GET /` | Serves `web/templates/index.html` (404 for other paths) |
| `GET /static/...` | Static assets under `web/static` |
| `POST /api/generate` | Body: `{ "topic", "chapters" }`. Validates `chapters` in `[1, 50]`. Starts **`generator.GenerateBook`** in a goroutine; returns JSON `started` immediately. |
| `GET /ws` | WebSocket; **`broadcastMessage`** sends `ProgressMessage` JSON to all clients (generation start / success / error). |
| `GET /api/books` | JSON list of books from `storage.GetAllBooks` (directories under `books/` with `README.md`, newest first). |
| `GET /api/book?id=...` | Book metadata + chapter list (without full content). |
| `GET /api/chapter?book=...&file=...` | Single chapter Markdown as JSON `{ "content" }`. |
| `GET /api/download?id=...` | ZIP stream of all `.md` files in the book directory. |
| `DELETE /api/delete?id=...` | Removes book directory (`os.RemoveAll`). |

**WebSocket security note:** `websocket.Upgrader.CheckOrigin` returns `true` for all origins, which is appropriate for local development but should be restricted in production.

**Storage security note:** `storage` rejects `..`, `/` in book IDs and chapter paths to limit directory traversal.

## CLI mode

Flags: `-web`, `-port`, `-topic`, `-chapters` (default 5), `-config` (default `config.json`). Without `-web`, `-topic` is required and `generator.GenerateBook` runs synchronously in the main goroutine.

## Output on disk

Under `books/<directory_name>/`:

- `README.md` — Title and TOC linking to chapter files.
- `01_<Title>.md`, `02_<Title>.md`, … — Chapter bodies (Markdown). If the model response already begins with a suitable `#` heading, it is kept; otherwise a `# Chapter N: Title` prefix is added.

## Frontend (summary)

`web/static/js/app.js` connects to `/ws` for status messages, posts to `/api/generate`, and uses the book/chapter/download/delete APIs to drive the sidebar and reader UI.

## Testing and quality

There is no `*_test.go` in the repository snapshot; verification is by running `go run main.go` in CLI or web mode with a valid `config.json`.

## Related documentation

The project’s primary user-facing setup and troubleshooting guide is **`README.md`** (installation, flags, troubleshooting).
