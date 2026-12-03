---
title: AI Agent Skills & llms.txt
description: Using Gosaz with AI coding agents (Claude Code, Codex, Cursor, OpenCode, Gemini CLI) via Agent Skills and llms.txt.
image: /social-card.png
---

# AI Agent Skills & `llms.txt`

Gosaz ships machine-readable documentation and modular **Agent Skills** (`agentskills.io` open standard) so AI coding assistants generate accurate, idiomatic Gosaz v0.2.x code instead of guessing APIs.

## `llms.txt` & `llms-full.txt`

This documentation site publishes clean Markdown indexes at build time:

- **`/gosaz/llms.txt`**: Concise, categorized directory of every documentation page with one-line summaries.
- **`/gosaz/llms-full.txt`**: Single-file Markdown bundle of the core Gosaz documentation for direct context loading.

Point your AI editor, MCP docs tool, or RAG pipeline at `https://gosaz-dev.github.io/gosaz/llms.txt`.

## Agent Skills (`skills/`)

The Gosaz repository includes 9 task-focused skills under `skills/` (compatible with Claude Code, OpenAI Codex, Cursor, OpenCode, and Gemini CLI):

| Skill | Covers |
|---|---|
| `gosaz-cli` | `saz new`, `add`, `auth`, `generate`, `makemigrations`, `migrate`, `runserver` |
| `gosaz-models` | Schema DSL (`schema.*Field`), `Meta`, relations, and `ModelHooks` |
| `gosaz-orm` | `Manager[T]`, `QuerySet[T]`, `SelectRelated`/`PrefetchRelated`, transactions, `filter/` |
| `gosaz-migrations-schema` | Migration generation, apply, status, lint, rollback, and dirty-state recovery |
| `gosaz-admin` | `admin.Register`, `admin.Config[T]`, actions, permissions, React SPA, `UseDatabaseStores` |
| `gosaz-api` | `ViewSet`, `Serializer`, `api.Router`, auth, permissions, throttling, RFC 7807 errors |
| `gosaz-identity` | `saz auth`, `identity.SetupIdentitySystem`, password hashing, sessions, tokens |
| `gosaz-server` | `server.NewServer`, middleware, Viper config, `GOSAZ_*` env vars, `server.WithDatabase` |
| `gosaz-contributor` | Contributing to the Gosaz repository itself (Go tests, Playwright, docs, CI) |

Each skill includes a concise `SKILL.md` (with explicit negative triggers so agents pick the right skill), pure-Markdown `references/`, `agents/openai.yaml`, and `eval_queries.json`.

## Root `AGENTS.md`

For contributors working inside the Gosaz repository, the root `AGENTS.md` defines the canonical package map, verification commands, engineering guardrails, and Git collaboration rules.
