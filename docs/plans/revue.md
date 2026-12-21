# Revue, a recipe for academic departments

*Roadmap row 243 of anahita-web. Asked for by the user on 2026-12-21. To be
decided: a first sketch, its scope and time not settled.*

## What it is for

A server for one academic department, a research group or a lab:
psychology at one university, long COVID research at another, climate
change at a third. Its researchers publish their papers with their data,
and the citations between papers are found, here and on the servers it
federates with. Its venues review papers from those servers
([peer-review.md](peer-review.md)). One more recipe in `anahita-recipes`,
as the others are ([recipes.md](recipes.md)), named in French as they are.

## What it runs and puts first

1. **Papers first:** a home of the latest papers, their titles, authors and
   abstracts; the department's venues and research groups beside them.
2. **On:** notes, articles, topics, groups (venues and research networks),
   events (seminars, defences, conferences), photos.
3. **Off:** channels and websites; videos, GIFs and sound. A server that
   wants recorded talks runs `videotheque`'s parts as well.
4. **Runs, beside the usual services:** `paper-service` and `paper-worker`
   (research papers, row 237), GROBID, and `review-service` (peer review,
   row 242).
5. **Who makes what:** researchers sign up with the university's address
   (verified domains, row 63); venues and research groups are made by
   administrators, a department's editors their admins.

## What the recipe holds

1. `config.env` with what is on and off, as above.
2. GROBID's container, given 2 to 4 GB of memory; the machine's size in the
   README raised by as much.
3. A README with its what-runs diagram, drawn by `docs/what-runs.py`.
4. `smoke.sh` green, then a try on a VM with a few real papers.

## Depends on

Rows 238 to 241 (files, submissions, versions, being told one was cited),
row 237 (research papers) and row 242 (peer review). The recipe can be
written once row 237's phase 1 is built, with peer review added when row
242's is.

## Size

| Part | Days |
| --- | --- |
| The recipe: config, GROBID, README, diagram, smoke test, a try on a VM | 1–2 |
| Its home page of papers in the web app | 1–2 |

## To decide

1. Its name: Revue, or another French word for it.
2. Whether a department's server is one server or one for each research
   group in it.
3. Whether it waits for peer review, or comes first with papers alone.

## Status

| Item | Where it stands |
| --- | --- |
| Sketch | ✅ 2026-12-21 |
| Scope and time | ⬜ to be decided |
| The recipe | ⬜ after row 237 |
