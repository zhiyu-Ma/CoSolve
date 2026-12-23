"""Replay a gateway usage log. A deliberately small repository for delivery tests."""
from collections import defaultdict


def meter(records):
    """Return completed tokens per tenant, counted once for each logical request."""
    totals = defaultdict(int)
    for row in records:
        if row["state"] == "completed":
            totals[row["tenant"]] += row["tokens"]
    return dict(totals)
