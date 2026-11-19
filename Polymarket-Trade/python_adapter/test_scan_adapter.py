import json
import time
import unittest
from decimal import Decimal

import httpx

from adapter import Feed, SCAN_MARKET_LIMIT, discover_markets, scan_pairs


def row(index, **overrides):
    return {"slug": f"market-{index}", "conditionId": f"0x{index:064x}",
            "clobTokenIds": json.dumps([str(index * 2), str(index * 2 + 1)]), "outcomes": '["No","Yes"]',
            "active": True, "closed": False, "acceptingOrders": True, "enableOrderBook": True,
            "feesEnabled": True, "feeSchedule": {"exponent": 1, "rate": "0.05"},
            "orderPriceMinTickSize": "0.01", "orderMinSize": "5", **overrides}


class ScanAdapterTests(unittest.IsolatedAsyncioTestCase):
    def setUp(self):
        self.feed = Feed([], scan_shares=Decimal(5))
        self.feed.reset()
        self.feed.online = True
        self.feed.markets = [m for pair in scan_pairs([row(1), row(2)]) for m in pair]
        self.stamp = time.time_ns() // 1_000_000 - 100

    def book(self, leg, **overrides):
        return {"event_type": "book", "asset_id": leg.token, "market": leg.condition,
                "timestamp": str(self.stamp), "tick_size": ".01", "min_order_size": "5",
                "asks": [{"price": ".48", "size": "5"}, {"price": ".53", "size": "20"}],
                "bids": [{"price": ".45", "size": "10"}], **overrides}

    async def verify_books(self, rows):
        async with httpx.AsyncClient(transport=httpx.MockTransport(lambda _: httpx.Response(200, json=rows))) as client:
            self.assertEqual(await self.feed.verify_scan_books(client), "")

    async def test_discovery_drops_ambiguous_markets_and_unknown_fees(self):
        rows = [row(1, outcomePrices='["0.50","0.50"]'), row(2, feeSchedule=None), row(3, enableOrderBook=False), row(4, version="v2"),
                row(5), row(6, clobTokenIds=["10", "12"]), row(7), row(8, conditionId=row(7)["conditionId"]),
                row(9, outcomes=None), row(10, clobTokenIds=[None, "99"]),
                *[row(i, feesEnabled=False) for i in range(20, 60)]]

        def listing(request):
            self.assertEqual(request.url.path, "/markets")
            self.assertEqual(request.url.params["order"], "volume24hr,liquidityNum")
            return httpx.Response(200, json=rows)

        async with httpx.AsyncClient(transport=httpx.MockTransport(listing)) as client:
            markets = await discover_markets(client, Decimal(5))
        self.assertEqual(len(markets), SCAN_MARKET_LIMIT * 2)
        self.assertEqual([(m.outcome, m.token, m.condition) for m in markets[:2]],
                         [("Yes", "3", row(1)["conditionId"]), ("No", "2", row(1)["conditionId"])])
        self.assertEqual({m.slug for m in markets}, {"market-1", *[f"market-{i}" for i in range(20, 43)]})
        self.assertEqual(markets[2].rate, Decimal(0))

    async def test_discovery_prioritizes_order_size_then_fees_then_liquidity(self):
        rows = [row(1, outcomePrices='["0.01","0.99"]', feesEnabled=False),
                row(2, outcomePrices='["0.55","0.45"]'),
                row(3, outcomePrices='["0.90","0.10"]', feesEnabled=False),
                row(4, outcomePrices='["0.25","0.75"]', feesEnabled=False),
                row(5, outcomePrices='["0.60","0.40"]', feesEnabled=False),
                row(6, outcomePrices='["NaN","0.49"]', feesEnabled=False)]
        async with httpx.AsyncClient(transport=httpx.MockTransport(lambda _: httpx.Response(200, json=rows))) as client:
            markets = await discover_markets(client, Decimal(5))
            bigger = await discover_markets(client, Decimal(100))
        self.assertEqual([m.slug for m in markets[::2]], [f"market-{i}" for i in (4, 5, 2, 6, 1, 3)])
        self.assertEqual(bigger[0].slug, "market-1")

    async def test_discovery_keeps_recovery_market_outside_liquidity_selection(self):
        def listing(request):
            if request.url.path == "/markets/slug/market-99":
                return httpx.Response(200, json=row(99))
            self.assertEqual(request.url.path, "/markets")
            return httpx.Response(200, json=[row(i) for i in range(1, 60)])

        async with httpx.AsyncClient(transport=httpx.MockTransport(listing)) as client:
            markets = await discover_markets(client, Decimal(5), "market-99")
        self.assertEqual(len(markets), SCAN_MARKET_LIMIT * 2)
        self.assertEqual([(leg.slug, leg.outcome) for leg in markets[:2]], [("market-99", "Yes"), ("market-99", "No")])

    async def test_batch_checks_book_identity_and_websocket_race_per_token(self):
        first, duplicated, wrong_condition, valid = self.feed.markets

        async def response(request):
            self.assertEqual((request.method, request.url.path), ("POST", "/books"))
            self.assertEqual(json.loads(request.content), [{"token_id": m.token} for m in self.feed.markets])
            self.feed.apply(self.book(first, timestamp=str(self.stamp + 1), asks=[{"price": ".48", "size": "2"}]))
            return httpx.Response(200, json=[self.book(first, timestamp=str(self.stamp + 2)), self.book(duplicated),
                                             self.book(duplicated), self.book(wrong_condition, market=first.condition),
                                             self.book(valid)])

        async with httpx.AsyncClient(transport=httpx.MockTransport(response)) as client:
            warning = await self.feed.verify_scan_books(client)
        self.assertIn("2 missing or invalid", warning)
        top = self.feed.snapshot(scan=True)["legs"]
        self.assertEqual(top[0]["asks"][0]["size"], "2")
        self.assertEqual([leg["book_ready"] for leg in top], [True, False, False, True])
        self.assertEqual([bool(leg["verification_batch"]) for leg in top], [False, False, False, True])

    async def test_scan_depth_limit_does_not_shorten_execution_or_restore_consumed_depth(self):
        for market in self.feed.markets:
            self.feed.apply(self.book(market))
        await self.verify_books([self.book(m) for m in self.feed.markets])
        scan = self.feed.snapshot(scan=True)
        self.assertEqual(len(scan["legs"]), 4)
        self.assertEqual(len(scan["legs"][0]["asks"]), 1)
        self.assertEqual(scan["legs"][0]["bids"], [])
        pinned = self.feed.snapshot("market-1")
        self.assertEqual(len(pinned["legs"]), 2)
        self.assertEqual(len(pinned["legs"][0]["asks"]), 2)
        self.assertTrue(pinned["legs"][0]["bids"])

        def buy(snapshot, token, name):
            return self.feed.fill(name, snapshot["generation"], snapshot["snapshot_id"], token,
                                  "buy", "5", ".48", "taker")

        with self.assertRaisesRegex(ValueError, "market or fee not available"):
            buy(pinned, self.feed.markets[2].token, "foreign")
        result = buy(scan, self.feed.markets[0].token, "winner")
        self.assertEqual(result["status"], "filled")
        self.assertEqual(len(result["execution_book"]["asks"]), 2)
        self.feed.apply(self.book(self.feed.markets[0], timestamp=str(self.stamp + 1)))
        await self.verify_books([self.book(m, timestamp=str(self.stamp + 1)) for m in self.feed.markets])
        self.assertEqual(buy(self.feed.snapshot(scan=True), self.feed.markets[0].token, "same-level")["status"], "unfilled")

    async def test_scan_buys_require_the_same_batch_even_after_fresh_websocket_updates(self):
        markets = self.feed.markets
        await self.verify_books([self.book(m) for m in markets])
        original = self.feed.snapshot("market-1")
        batch = original["legs"][0]["verification_batch"]
        self.assertTrue(batch)
        self.assertEqual(original["legs"][1]["verification_batch"], batch)

        def order(snapshot, request_id, side="buy", limit=".48"):
            return self.feed.fill(request_id, snapshot["generation"], snapshot["snapshot_id"], markets[0].token,
                                  side, "5", limit, "taker")

        self.feed.apply(self.book(markets[1], timestamp=str(self.stamp + 1),
                                  asks=[{"price": ".47", "size": "5"}]))
        mixed = self.feed.snapshot("market-1")
        self.assertTrue(all(leg["book_ready"] for leg in mixed["legs"]))
        self.assertEqual([leg["verification_batch"] for leg in mixed["legs"]], [batch, ""])
        for quote in (original, mixed):
            with self.assertRaisesRegex(ValueError, "unchanged same-batch books"):
                order(quote, "stale-buy")
        self.assertEqual(self.feed.consumed, {})
        self.assertEqual(order(mixed, "hedge", side="sell", limit=".45")["status"], "filled")

        await self.verify_books([self.book(m, timestamp=str(self.stamp + 1)) for m in markets])
        with self.assertRaisesRegex(ValueError, "unchanged same-batch books"):
            order(original, "replaced-batch")
        self.assertEqual(order(self.feed.snapshot("market-1"), "fresh-buy")["status"], "filled")

    async def test_exact_racing_rest_confirmation_publishes_new_cohort(self):
        rows = [self.book(m, timestamp=str(self.stamp + 1)) for m in self.feed.markets]
        prior = None

        async def exact_response(_):
            nonlocal prior
            for row in rows:
                self.feed.apply(row)
            prior = self.feed.snapshot(scan=True)
            return httpx.Response(200, json=rows)

        async with httpx.AsyncClient(transport=httpx.MockTransport(exact_response)) as client:
            self.assertEqual(await self.feed.verify_scan_books(client), "")
        current = self.feed.snapshot(scan=True)
        self.assertNotEqual(current["snapshot_id"], prior["snapshot_id"])
        self.assertTrue(all(not leg["verification_batch"] for leg in prior["legs"]))
        cohorts = {leg["verification_batch"] for leg in current["legs"]}
        self.assertEqual(len(cohorts), 1)
        self.assertNotIn("", cohorts)

    async def test_missing_refreshed_metadata_disables_only_missing_market(self):
        def refresh(request):
            self.assertEqual(request.url.params.get_list("condition_ids"), [row(n)["conditionId"] for n in (1, 2)])
            self.assertEqual(request.url.params["closed"], "any")
            return httpx.Response(200, json=[row(2, feeSchedule={"exponent": 1, "rate": "0.065"})])

        async with httpx.AsyncClient(transport=httpx.MockTransport(refresh)) as client:
            updated = await self.feed.refresh_scan_markets(client)
        self.assertEqual([m.accepting for m in updated], [False, False, True, True])
        self.assertEqual([m.rate for m in updated[2:]], [Decimal(".065"), Decimal(".065")])
