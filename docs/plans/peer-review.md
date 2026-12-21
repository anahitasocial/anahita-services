# Peer review between servers

*Roadmap row 242 of anahita-web. Asked for by the user on 2026-12-21, for
the Revue recipe ([revue.md](revue.md)). To be decided: a first sketch, its
scope and time not settled.*

## The question

Asked by the user on 2026-12-21: academic departments, each with a server
of the Revue recipe, upload and share research papers, and review papers
from the other institutions their servers federate with. From start to
finish, how does a researcher review a paper from another server? And each
paper comes with its data and supporting material, for its reviewers.

## What it builds on

| Row | What | Why |
| --- | --- | --- |
| 237 | Research papers ([research-papers.md](research-papers.md)), phases 1 and 2 | The paper, its versions and its details, here and on other servers; citations, which help find reviewers |
| 238 | Files attached to a post, and links signed for named people | A paper's data and supporting material; the reviewers' access to them |
| 239 | Submissions to a group | A paper submitted to a venue, which its editors take or send back. Peer review adds reviewers, rounds, a form and decisions on top |
| 240 | Versions people can see | A paper's next version, and what changed |
| 241 | Being told one's post was cited | |
| 73 | Groups on the fediverse (done) | A venue is a group, followed by servers elsewhere |
| 63 | Verified domains (done) | A venue's university; conflicts by institution |
| 71 | Licences on posts | The licence of a paper and of its data |
| 123 | Direct messages: private addressing | Confidential review only (phase 2) |

Anahita AI (row 117) and research papers come first (the user,
2026-12-21). Peer review itself needs no model; the AI may help later (reviewers suggested by
meaning, the reviews in brief for the editor, data links checked), each a
proposal a person confirms.

## Open or confidential

1. **Open review, first:** the paper is a public preprint; its reviews and
   its decision are public, signed or as "Reviewer 1". eLife, PREreview and
   Peer Community In review this way. It needs nothing of federation that
   is not built: what is public goes to other servers today.
2. **Confidential review, after row 123:** the paper, its data and its
   reviews are seen only by the editors, the reviewers and the authors
   until a decision. It needs posts addressed to named people on other
   servers, which direct messages bring.

Each venue chooses one, and whether reviews are signed or anonymous.

## Who takes part

1. **Authors,** researchers on their department's server.
2. **A venue:** a group on any Revue server, "Long COVID Review" for one. Its
   admins are its **editors**.
3. **Reviewers,** researchers on any server the venue's federates with.

## From start to finish

1. **Submitting,** in the composer, a step at a time: the paper (row 237);
   its data and material (below); its declarations: funding, ethics
   approval, conflicts of interest, a licence (row 71); and where it goes, a
   venue. With open review it is published as a preprint and submitted to
   the venue at once.
2. **The editor's check:** a checklist the venue sets (a data statement, the
   data's links answer, ethics declared). The editor sends it for review, or
   back to its authors with a note.
3. **Inviting reviewers:**
   1. **Found** among people on federated servers by topic and ORCID iD, and
      by the citations of row 237: who wrote what this paper cites, or who
      cites what it cites.
   2. **Conflicts shown:** its co-authors, and people of the same
      institution (verified domains). The editor decides; the server warns.
   3. **The invitation** reaches the reviewer's server: the title, the
      abstract, the venue and the date it is due; a notification there with
      Decline and Accept. Accepting asks for any conflict of their own.
4. **Reviewing:**
   1. **The paper and its material** open from the server they are on. With
      confidential review, by links signed for that reviewer, which expire
      on the day the review is due.
   2. **A review is a kind of post,** made in the composer, as every kind
      is, from the accepted invitation: a summary; the major and the minor
      points, each able to point to a page, a section, a figure, a file or a
      line; whether the data and the code bear out what is concluded; a
      recommendation (accept, minor changes, major changes, decline); and
      words for the editor alone. A draft is kept, seen by its writer
      alone, until it is sent.
   3. **Sent,** it is tied to the version of the paper it reviews, and goes
      to the venue.
5. **The decision:** the editor reads the reviews, writes a letter and
   sends it. The authors are told on their server, with the reviews:
   1. **signed,** under their reviewers' names;
   2. **anonymous,** posted again by the venue as "Reviewer 1": on
      ActivityPub every post carries who wrote it, so only the venue can
      speak for its reviewer. The editor knows who wrote it.
6. **A revision:** the authors send the paper's next version (row 240) and
   its material, with an answer to each point; the reviewers are asked
   again, see what changed, and it goes round as many times as it needs.
7. **The end:**
   1. **Accepted:** the paper says "Peer reviewed by Long COVID Review,
      round 2, 2027-03-14", that statement signed by the venue's server
      (row 237's server signature), with what the review went through
      under it.
   2. **Open review:** the reviews and the letter are public, and can be
      cited.
   3. **Declined:** the authors are told, and the preprint stays theirs.

## Data and supporting material

A step of the composer's own, for the paper and every version of it:

1. **Small files** attached (row 238): tables, figures, code, forms.
2. **Datasets** deposited where they belong and linked by their DOI:
   Borealis, Canada's Dataverse; Zenodo; OSF. Their title, size and licence
   read from DataCite (link-preview-service). The link is kept, not a copy.
3. **Code** by its repository and a DOI (Zenodo) or a Software Heritage
   identifier, so that reviewers see the version the paper used.
4. **A data statement,** asked for every time. Data that cannot be shared,
   as a long COVID study's patients', says how access is granted, and to
   whom.

## Between servers

1. **Phase 1:** the paper is an `Article` (row 237); an invitation is an
   `Invite` of the reviewer, as an event's is; a review is a post of its
   own kind, its paper's version named; a decision goes to the authors as a
   post from the venue. Anahita's own JSON-LD context carries what Anahita
   alone reads.
2. **Phase 3, COAR Notify:** the protocol on ActivityStreams 2.0 and Linked
   Data Notifications by which repositories and review services say
   "please review this", "a review is published" and "this is endorsed"
   (PREreview, Peer Community In, DSpace). Speaking its kinds lets a Revue
   server work with them too. To be read in full before it is built.

## What is built

1. **`review-service`,** new: a venue's settings (open or confidential;
   signed, anonymous or either; its checklist), the rounds of a
   submission, invitations and their due dates, conflicts declared, the
   review as a kind of post, decisions and their letters.
2. **actor-service:** an ORCID iD on a profile, proven by signing in with
   ORCID.
3. **file-grpc-service:** links signed for a reviewer, expiring on the day
   due (row 238's, given a date).
4. **link-preview-service:** datasets and code read from DataCite, Crossref
   and Zenodo by their DOI.
5. **activitypub-service:** invitations, reviews and decisions between
   servers; private addressing for phase 2 (row 123); COAR Notify in
   phase 3.
6. **notification-service:** invited to review, a review due in three days,
   a review sent, a decision, a revision.
7. **search-service:** people by the topics they write and review on, and
   by ORCID iD.
8. **The sweeper:** reminders before a review is due; an invitation not
   answered in time withdrawn.
9. **The web app:** the composer's Review kind and the paper's data step;
   the venue's submissions, built as Administration › Reports is, each with
   its checklist, its reviewers and their dates, the reviews and the
   letter; the reviewer's invitation card and a Reviews page of what is due
   and when; the authors' standing of a submission, its decision, and
   Send a revision; a profile's Reviews tab, and its ORCID iD shown as
   proven. Every string in every base.

## Size, a first guess

| Phase | What | Days |
| --- | --- | --- |
| 1 | Open review: the data step, venues, the editor's checklist, invitations, the review, decisions, revisions, the signed end; ORCID on profiles | 8–12 |
| 2 | Confidential review, after row 123: private addressing, links that expire, anonymous reviews through the venue | 5–7 |
| 3 | COAR Notify; reviews added to reviewers' ORCID records (ORCID's member API) | 3–5 |

## To decide when it is built

1. Whether a venue may be confidential at all before phase 2, its papers
   kept to its own server until then.
2. How long a reviewer has by default, and how many reminders.
3. Whether a declined paper's reviews are shown, with open review.

## Status

| Item | Where it stands |
| --- | --- |
| Sketch | ✅ 2026-12-21 |
| Scope and time | ⬜ to be decided |
| Phase 1, open review | ⬜ after rows 237, 238, 239, 240 |
| Phase 2, confidential review | ⬜ after row 123 |
| Phase 3, COAR Notify and ORCID | ⬜ |
