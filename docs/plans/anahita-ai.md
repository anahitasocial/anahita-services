# Anahita AI (item 95)

Asked for by the user on 2026-10-29, from a brief with seven candidate
features: a model that helps administrators, authors and readers, run as a
service of its own, with the model chosen by the installation. Nothing is
built yet. The brief proposed statistics for administrators first; the user
chose on 2026-10-29 to begin with the quickest and simplest instead,
**alt-text drafts**, which is the work in progress. It needs no statistics,
events or tables of its own, and takes every step from the composer to a
model and back that the later phases take.

## What there is

| What | Where it stands |
| --- | --- |
| AI of any kind | None in the services, the web app or anahita-mcp |
| Events between services | RabbitMQ, exchange `anahita_events` (`anahita-libs/event/`): posts added, edited and deleted, profiles, signups, follows. No event when a report is filed |
| Statistics for administrators | None by period. NodeInfo counts people (all, active in 30 and 180 days) and local posts (`auth-service`, `CountInstanceUsage`); `GET /reports/cases/summary` counts open cases |
| anahita-mcp | Public docs and the API reference only: no tokens, no API calls, and it promises to send nothing. Not where administrators' tools go ([Anahita MCP](../ai-agents.md)) |
| Alt text | Built (item 46): written by hand in the composer, kept in `photo_files.alt_text` |
| A post's language | Kept in `nodes.language`, chosen by the author (item 20) |
| Translation | Built: [translation.md](done/translation.md) (item 43), Bergamot and DeepL behind one interface, in a `translation-service` ([Translating posts](../translation.md)) |
| Search | Plain SQL (`graph-grpc-service/data/repositories/access_search.go`). MySQL 9.6 Community has a `VECTOR` type but not the functions to compare vectors (those are HeatWave's), so meaning-based search would need a store of its own |

## Principles

1. **Off unless the installation turns it on.** Where the service is not
   running, the web app shows none of it, as with the recommendation and
   ActivityPub services.
2. **The model is the installation's choice.** One interface, written to by
   each provider:
   - **Ollama**, a model run on the installation's own machines, which the
     documentation leads with, for the reason storage is any S3-compatible
     store and not one company's ([cloud-neutral.md](done/cloud-neutral.md));
   - **any OpenAI-compatible server** (vLLM, LM Studio and others);
   - **Anthropic**, for an installation that would rather pay for a larger
     model.
3. **Nothing leaves the installation that its people did not agree to.**
   With a provider outside it, only what is open to everybody is sent, as
   for translation; the administrators' settings and the docs say in plain
   words which provider is in use. Counts sent for a question about
   statistics carry nobody's posts.
4. **It suggests; people decide.** A draft is edited by its author before
   anything is saved; a flag goes to a human; nothing is removed, hidden or
   ranked by the model.
5. **Nobody is tracked.** Statistics are counts for the whole server, never
   for one profile. Suggestions of whom to follow come only from interests a
   person has stated. No ranked default feed.
6. **Nothing waits for the model.** The core services never call this one.
   It reads the event bus and the core's read APIs, keeps its own tables
   (`ai_` before their names, made by `migration-job`), and the web app calls
   it directly. When it is down or slow, only its buttons are missing.

## Phase 0 · The service

1. `ai-service/`, laid out like the others: `cmd/api`, its own `go.mod`,
   `go.work`, `dockerfiles/ai.dockerfile`, `k8s/base/services/ai.yml` in
   `k8s/base/kustomization.yml`, Makefile targets, `docker-compose.yml`, and
   Ollama in compose for development.
2. `ai-service/provider/`: the interface (`Complete`, with tools;
   `Describe`, for a picture; `Embed` later), the three providers, and their
   settings:

   | Setting | What it is |
   | --- | --- |
   | `AI_PROVIDER` | `ollama`, `openai` or `anthropic`; empty is off |
   | `AI_MODEL` | The model for text |
   | `AI_VISION_MODEL` | The model for pictures; empty is no alt-text drafts |
   | `AI_BASE_URL` | The provider's address, for Ollama and OpenAI-compatible servers |
   | `AI_API_KEY` | The provider's key, from a secret |

3. Signing in as everywhere else (`anahita-libs/middleware/oauth.go`), the
   routes in the API reference through `apidoc`, and limits for each person
   with the shared limiter.
4. `GET /ai/status`: which features are on, so the web app shows only those.
5. Usage kept as counts: calls and tokens for each feature, each day.
   Questions and answers are not kept.

## Phase 1 · Alt-text drafts (in progress)

- `POST /ai/photos/:id/describe`: a draft description from the vision
  model.
- **Suggest** beside the description field in the composer
  (`PhotoFilesEditor.jsx` in anahita-web): it fills the field, the author
  changes what they like, and nothing is saved until they post. A line
  beside it says the words are a model's draft.

Phase 0 is built only as far as this needs: one provider, the one route,
its settings and its deployment. The other providers follow with phase 2.

**What it costs to run,** for a draft of about 1,600 tokens of picture and
a short instruction in, and about 100 words out:

| Model | A draft | 1,000 a month | 10,000 a month |
| --- | --- | --- | --- |
| Claude Haiku 5.5 ($0.10 and $0.50 a million tokens, in and out) | about $0.0002 | about $0.25 | about $2.50 |
| Claude Sonnet 5.5 ($2 and $10) | about $0.005 | about $5 | about $50 |
| A model run on the installation's own GPU server, left on | — | roughly $400–500, whatever the number | the same |
| A model run on a CPU server with 16 GB | — | roughly $60–120, at 10–30 seconds a draft | the same |

Prices as Anthropic lists them on 2026-10-29; the servers' are rough and
to be checked. The service itself is one small pod on the cluster already
running. Claude Haiku 5.5 to begin with; a model run in the installation is
the choice the docs offer an operator who keeps everything in. With a
provider outside the installation the photo goes to it, so the line beside
**Suggest** says where.

## Phase 2 · Statistics, and asking about them

- **Statistics, useful without a model:** `GET /admin/statistics` with
  `from`, `to` and `interval` (`day`, `week`, `month`), for administrators,
  in auth-service. New accounts, active accounts, local posts by kind,
  groups and events made, abuse cases opened and resolved, profiles and
  servers from elsewhere seen. One count query each, named constants laid
  out a clause a line.
- **A Statistics page** in Server settings: a period, a few numbers, a small
  chart for each.
- **Ask:** a box on that page. "How many new accounts this week?" goes to
  `POST /ai/admin/ask`; the model's only tools are the statistics, with the
  period as their argument. The answer is a sentence, the numbers it came
  from and the period taken, with a link to the chart. It reads only, sees
  no post or profile, and keeps nothing.

## Phase 3 · Translation through the model

Once item 43 is built, the provider here becomes one more translation
service behind its interface. The original stays a tap away, as item 43
has it. Waits for item 43.

## Phase 4 · A thread in brief

- `GET /ai/threads/:id/summary`: a few lines, each linking to the reply it
  comes from.
- Kept in `ai_summaries`, and made again when the thread's
  `node.medium.*` events say it has changed.
- **Summarize** in the menu of a long thread only, past a number of
  replies the installation sets.

## Later, each to be planned on its own

| Feature | What it needs first |
| --- | --- |
| Search by meaning | Embeddings, a store to compare them in, the posts already here embedded, and what other servers allow |
| Groups and people to follow, from stated interests | A place for a person to state them; the recommendation service |
| Help with moderation | A `report.filed` event, flags with their reasons in the abuse-case queue, and examples to measure it against before it is trusted |
| Open science and the knowledge graph | Its own section, below |

## Open science and the knowledge graph

Asked for by the user on 2026-10-29: scientific and knowledge-graph uses,
for the research groups, libraries, universities and newsrooms Anahita is made
for. Anahita began as tools for open learning and open science (item 50),
and everything in it already sits on one graph ([the-graph.md](../the-graph.md)):
people, groups, events and posts are nodes, and a post citing another is an
edge that search and recommendations count (item 60). What a model adds is
the world outside the server, the papers, datasets and topics posts talk
about, as nodes of their own. **The model proposes; a person confirms.**
Nothing it proposes becomes an edge until the post's author accepts it.

**Order, set by the user on 2026-12-21:** this service, its alt-text drafts
and then citations from papers come before research papers
([research-papers.md](research-papers.md), row 237) and peer review
([peer-review.md](peer-review.md), row 242), which build on them.

| Use | What it does | What it needs first |
| --- | --- | --- |
| **Citations from papers** | A link or a PDF shared in a post gives its details (title, authors, year, DOI), checked against Crossref or DataCite, and the paper becomes a node: every post about it found from it | Nodes for things outside the server; link previews, which already read a link |
| **A knowledge graph** | Topics, methods and datasets a post names proposed as nodes and edges, for its author to accept: what a community knows, laid out as the graph it already has | Citations from papers |
| **Answers with their sources** | A question asked of a group or a whole server, answered only from its posts, each claim linked to the post it came from; "nothing here says" when nothing does | Search by meaning |
| **Related work** | Beside a post or a paper: the posts and papers nearest it, by meaning and by the graph, each with why | Search by meaning, citations from papers |
| **A group's research in brief** | What a research group discussed in a week or a term, with links, for those who missed it | A thread in brief (phase 4) |

Each is open in the same way as the rest: what is read from the graph is
only what the person asking may see, and nothing private goes to a provider
outside the installation. The graph's new nodes federate as links, not as
anything other servers must understand. To be planned with item 50.

## How much

In sessions of about 4 hours, as the roadmap counts them, each with its
docs, its strings in every base language, tests, and a look in headless
Chrome.

| Phase | Sessions |
| --- | --- |
| 0 · The service, as far as phase 1 needs it | 1½–2 |
| 1 · Alt-text drafts | 1–2 |
| 0 · The other providers | 1 |
| 2 · Statistics and the page | 2 |
| 2 · Ask | 2–3 |
| 3 · Translation through the model, after item 43 (itself 3–4) | 1 |
| 4 · A thread in brief | 3–4 |
| **Phase 1, with the service it needs** | **3–4** |
| **Phases 0 to 2** | **7–10** |

The features kept for later are larger: search by meaning about 8–12,
suggestions from interests 5–6, help with moderation 8–12 and the examples
to measure it; open science and the knowledge graph 12–16, citations from
papers first (4–5).

## Open

- The service's name: `ai-service`, or a plain word for what it does.
- Whether Ask, which sends only counts, may use a provider outside the
  installation when the rest is kept to a model run in it.

## Checking it

- `go test ./...` in `ai-service` and auth-service, with a provider that
  answers what the test says.
- On the development stack with Ollama: ask how many accounts were made this
  week, and compare with a count in MySQL.
- Headless Chrome at 1280×900 and 390×844: the Statistics page, Ask, and
  Suggest in the composer.

## Documentation

| Page | What changes |
| --- | --- |
| `docs/ai.md` (new) | The service, its settings, the providers, what is sent where |
| [Anahita MCP](../ai-agents.md) | That it is not this service |
| [README](../README.md) | The new page and this plan |
| anahita-web `docs/README.md` | Suggest, the Statistics page, Summarize |
| anahita.io `src/data/ai.js` | A feature's state when it changes: planned, in progress, built |
| The API reference | The new routes, through `apidoc` |

## Status

| Phase | State |
| --- | --- |
| 0 · The service | 🚧 as far as phase 1 needs it |
| 1 · Alt-text drafts | 🚧 |
| 2 · Statistics and Ask | ⬜ |
| 3 · Translation through the model | ⬜ |
| 4 · A thread in brief | ⬜ |
