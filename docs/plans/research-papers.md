# Research papers, and the citations between them

*Roadmap row 237 of anahita-web. Asked for by the user on 2026-12-21. To be
decided: a first sketch, its scope and time not settled.*

## The question

Asked by the user on 2026-12-21: several Anahita servers, each a
department of a university (psychology, long COVID research, climate
change), at several universities. When a researcher uploads a paper, find
whether it cites a paper uploaded here or on another of those servers; make
a citation to it, and tell its authors that they were cited. Everything
here first; across servers, by ActivityPub, AT Protocol or both, after.
Then: can the files be signed, so that where a paper came from (SFU, UBC,
the University of Toronto) can be proven?

## What there is now

1. **Citations between posts:** `edge.medium.citation.v1`, from an article
   or a topic to the post it cites ([The graph](../the-graph.md)), counted by
   search and suggestions and never fading
   ([How things are found](../how-things-are-found.md)). Only articles and
   topics cite (the user, 2026-12-12); papers would join them.
2. **No paper, and no PDF:** the kinds of post are notes, articles, topics,
   photos, sounds, videos, collections and timelines.
3. **Groups on the fediverse** (row 73): a group's posts reach every server
   that follows it, as `Announce`s, and remote posts are kept here.
4. **Verified domains** (row 63): a profile or a group proves a domain with
   a DNS record.
5. **Anahita AI** ([anahita-ai.md](anahita-ai.md), row 117) comes first
   (the user, 2026-12-21): its alt-text drafts, then "Citations from
   papers", the citation analysis this plan builds on. Matching a
   reference by its DOI, Crossref and OpenAlex needs no model; the AI's
   part is what they cannot settle.

## What it would be

### A paper, here

1. **A kind of post of its own,** `paper`: its PDF in storage, and its
   title, authors (with their ORCID iDs where known), year, DOI, abstract
   and references. Its service is decided when it is built: text-service,
   beside articles, or one of its own.
2. **Made in the composer, a step at a time,** as every post is: the PDF;
   the details read from it, for its author to put right; its references,
   each shown with what it was matched to; then Publish. Nothing half-made
   goes to other servers.
3. **Read by a worker,** as videos are: **GROBID**, the open-source tool
   that reads a paper's header and every reference in it, with their DOIs
   where they are printed. A reference with no DOI is looked up in Crossref
   or OpenAlex. No model is needed for any of it, and every match can be
   explained.
4. **Its identifiers kept in a table:** the DOI, an arXiv or PubMed ID, and,
   for a paper with none, a fingerprint of its title, first author and
   year; each pointing to a paper here or on another server.
5. **A reference that matches** becomes a citation, and the cited paper's
   authors get a notification of a kind of its own, "Your paper was cited".
6. **A reference that does not, yet, is kept** with its identifiers. When a
   paper with that DOI arrives later, uploaded here or come from another
   server, the references waiting for it are matched then, and its authors
   told. Which paper came first does not matter.
7. **Only where it may be seen:** a citation is made, and its authors told,
   only when they may see the citing paper. A department server open to its
   members alone cites its own papers among them.

### Across servers: ActivityPub first

1. **A paper goes out as an `Article`,** its PDF attached, its DOI and its
   references in properties of Anahita's own JSON-LD context. Another
   Anahita server reads them all; any other server shows an article with
   its PDF.
2. **Which papers there are elsewhere:** a research network is an Anahita
   group ("Long COVID research"), followed by each department's server.
   What is posted to it reaches every one as it does now (row 73), and each
   keeps the papers' identifiers in its own table: matching a paper on
   another server is a lookup here.
3. **Telling an author elsewhere:** the citing paper is addressed to the
   cited paper's authors as well, as a mention is. Their server, if it is
   Anahita, makes the citation and tells them; any other shows a mention.
   A citation asks nobody's leave, as in publishing; a quote does
   ([Federation](../federation.md#quotes)).

### Then AT Protocol

After Anahita runs its own PDS (row 72):

1. **A paper is a record** of a kind of Anahita's, with its references as
   DOIs, in each researcher's repository. A shared format for scholarly
   records on AT Protocol, if one has taken hold by then, is used instead.
2. **Every paper on the network can be matched,** with no groups:
   atproto-service follows records of that kind through Jetstream, as it
   listens now.
3. **Bluesky's app shows none of it,** and tells nobody: on Bluesky a paper
   is a post with a link. Only Anahita servers, and other apps that read the
   same format, see the papers and their citations.

### Where Anahita AI comes in

Before this plan, by the user's order of 2026-12-21: the service, its
alt-text drafts, then citations from papers, which reads a paper's details
and proposes what a reference is when the reader and Crossref cannot settle
it. Then the knowledge graph's topics, methods and datasets, and related
work, as the AI plan has them. The model proposes; a person confirms.

## Where a paper came from

Three ways, each proving something different:

| Way | Proves | Who can check it | Days |
| --- | --- | --- | --- |
| **The server's signature** | The file was published by this server's domain (`psychology.sfu.ca`), unchanged | Anahita servers | 1 |
| **A signature in the PDF** (PAdES) | Signed by the university's certificate, which Acrobat and other readers show | Anybody with the file | 1–2 to check, 2–3 to sign |
| **Content Credentials** (C2PA) | As for photos (row 131), if PDF tools read it | Tools that read C2PA | after row 131 |

1. **The server's signature:** the PDF's SHA-256 hash, signed with the key
   every actor has already, sent in the `Article`. A server that fetches the
   PDF checks it against the hash, and knows which server sent it, over HTTP
   signatures as now. A group on another server can show its university
   by a verified domain (row 63).
2. **A signature in the PDF:** the university signs, with a document-signing
   certificate from an authority the readers trust (Adobe's AATL, the EU's
   lists). Anahita cannot make SFU's signature without SFU's key, so either:
   1. **the university signs before upload,** its library or research
      office, and Anahita checks it on upload and says "Signed by Simon
      Fraser University", as row 131 will for a photo's credentials; or
   2. **the university gives the server a certificate of its own** (for
      `psychology.sfu.ca`), and Anahita signs each PDF as it is published,
      the key kept in AWS KMS (`CRYPT_BACKEND`), never on a disk.

   A PDF changed or saved again loses its signature; the original stays on
   the server, with its hash.
3. **Content Credentials:** the C2PA standard covers PDFs; how many PDF
   tools read it is to be checked before relying on it. If they do, one
   `credentials-service` serves photos and papers.

**What none of them proves:** that the university stands behind the paper,
that it was reviewed, or who wrote it. Its authors are shown by their ORCID
iDs, checked against ORCID.

## Size, a first guess

| Phase | What | Days |
| --- | --- | --- |
| 1 | A paper here: the kind, the composer's steps, the worker with GROBID, Crossref and OpenAlex, identifiers, citations, notifications, references waiting for their paper; the server's signature | 7–10 |
| 2 | ActivityPub: a paper as an `Article`, research groups, telling authors on other servers | 4–6 |
| 3 | Signatures in the PDF: checked on upload; signing with a university's certificate when one asks | 1–2, then 2–3 |
| 4 | AT Protocol, after row 72 | 4–6 |

Anahita AI's part is the AI plan's.

## To keep in mind

1. **GROBID** is a Java service that needs 2 to 4 GB of memory. Papers are an
   optional part a server turns on, as video is; a department's server
   does, a small community's need not.
2. **Phase 1 stands on its own.** Phase 2 uses federation built already.
3. **Measured first:** how well GROBID reads the kinds of paper these
   departments write, on a few dozen real ones, before the composer's steps
   are drawn.

## Depends on

Anahita AI (row 117) first, its alt-text drafts and citations from papers
(the user, 2026-12-21). Then three rows built for every recipe first (the user, 2026-12-21): files
attached to a post, with links signed for named people (row 238), for the
PDF and its data; versions people can see (row 240), for a paper's next
version; and being told one's post was cited (row 241), the notification
this plan's citations use. Then groups on the fediverse (row 73, done) and verified domains (row 63, done)
for phase 2; Anahita as an AT Protocol server (row 72) for phase 4; Content
Credentials (row 131) for C2PA.

## Status

| Item | Where it stands |
| --- | --- |
| Sketch | ✅ 2026-12-21 |
| Scope and time | ⬜ to be decided |
| Phases 1 to 4 | ⬜ |
