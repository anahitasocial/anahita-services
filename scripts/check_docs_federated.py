#!/usr/bin/env python3
"""Check that every page of the docs about a feature says, first, where it goes.

Whoever starts reading a page should know at once whether what it describes
reaches the fediverse, Bluesky, both, or stays on this server (the user,
2026-12-11). So the first paragraph under a page's title, after the trail
of links if it has one, opens with one of four sentences:

    On the fediverse and Bluesky
    On the fediverse; not on Bluesky
    On Bluesky; not on the fediverse
    Stays on this server

and may go on, on the same line, to say what differs within the page
("...; timelines on the fediverse only."). anahita.io shows it with the
networks' marks; the API reference says the same of each of its parts.

Pages for whoever runs or builds a server, not about a feature, are left
out below. A new page is about a feature unless it is added there.

Run from the repository root:  python3 scripts/check_docs_federated.py
"""

import re
import sys
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent

OPENINGS = (
    'On the fediverse and Bluesky',
    'On the fediverse; not on Bluesky',
    'On Bluesky; not on the fediverse',
    'Stays on this server',
)

# Not about a feature: for whoever runs, builds or chooses a server.
NOT_FEATURES = {
    'README', 'ai-agents', 'api', 'architecture', 'configuration',
    'customising', 'deploying', 'deploying-eks', 'developing', 'features',
    'federation-gotosocial', 'federation-lab', 'federation-mastodon',
    'federation-pixelfed', 'getting-started', 'grpc', 'instance-features',
    'licensing', 'load-test', 'operating', 'post-quantum', 'releases',
    'setting-up', 'the-graph', 'web-shell', 'why-anahita',
}


def opening(text):
    """The first paragraph under the title, past the trail of links."""
    lines = text.splitlines()
    i = 0
    while i < len(lines) and not lines[i].startswith('# '):
        i += 1
    i += 1
    while i < len(lines):
        line = lines[i].strip()
        if line and not line.startswith('[Documentation](README.md)'):
            return line
        i += 1
    return ''


def main():
    failed = []
    for path in sorted((ROOT / 'docs').glob('*.md')):
        if path.stem in NOT_FEATURES:
            continue
        line = opening(path.read_text())
        if not line.startswith(OPENINGS):
            failed.append(f'docs/{path.name}: opens with "{line[:60]}", not with where it goes ("On the fediverse and Bluesky." ...)')
    for f in failed:
        print(f)
    if failed:
        print(f'{len(failed)} page(s) do not say first where what they describe goes (scripts/check_docs_federated.py).')
        sys.exit(1)
    print('Every feature page says first where it goes.')


if __name__ == '__main__':
    main()
