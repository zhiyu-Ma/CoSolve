import unittest
from meter import meter


def event(tenant, request, tokens, state="completed"):
    return dict(tenant=tenant, request=request, tokens=tokens, state=state)


class MeterTests(unittest.TestCase):
    def test_stable_replay(self):
        item = event("A", "req1", 80)
        self.assertEqual(meter([item, item]), {"A": 80})

    def test_tenants_are_independent(self):
        self.assertEqual(meter([event("A", "k", 8), event("B", "k", 5)]),
                         {"A": 8, "B": 5})

    def test_partial_and_failed_not_billable(self):
        self.assertEqual(meter([event("A", "x", 3, "partial"),
                                event("A", "x", 5, "failed"),
                                event("A", "x", 7)]), {"A": 7})

    def test_first_completed_wins(self):
        rows = [event("A", "x", 80), event("A", "y", 5), event("A", "x", 90)]
        self.assertEqual(meter(rows), {"A": 85})


if __name__ == "__main__":
    unittest.main()
