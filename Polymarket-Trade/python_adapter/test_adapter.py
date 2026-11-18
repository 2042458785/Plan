import asyncio
import json
import time
import unittest
from decimal import Decimal
from unittest.mock import patch

import httpx

from adapter import Feed, Market


class FeedTests(unittest.IsolatedAsyncioTestCase):
    def setUp(self):
        self.feed = Feed([("a", "No"), ("b", "No")])
        self.feed.reset()
        self.feed.online = True
        self.feed.markets = [
            Market(slug, "No", slug, "condition-" + slug, Decimal(".01"), Decimal(5), Decimal(".05"), True)
            for slug in ("a", "b")
        ]
        self.base = time.time_ns() // 1_000_000 - 100
        for token in ("a", "b"):
            self.full_book(token, self.base)

    def raw_book(self, token="a", stamp=None, size="8"):
        return {"event_type": "book", "asset_id": token, "market": "condition-" + token,
                "timestamp": str(self.base if stamp is None else stamp),
                "tick_size": ".01", "min_order_size": "5",
                "asks": [{"price": ".48", "size": size}], "bids": [{"price": ".45", "size": "10"}]}

    def full_book(self, token, stamp):
        self.feed.apply(self.raw_book(token, stamp))

    def delta(self, stamp, size):
        self.feed.apply({"event_type": "price_change", "market": "condition-a", "timestamp": stamp,
                         "price_changes": [{"asset_id": "a", "side": "SELL", "price": ".48", "size": size}]})

    def fill(self, snapshot, request_id="req", side="buy", shares="5", limit=".48", order_type="FOK"):
        return self.feed.fill(request_id, snapshot["generation"], snapshot["snapshot_id"], "a",
                              side, shares, limit, "taker", order_type)

    def resolve(self, snapshot, request_id="req", shares="5", limit=".48"):
        return self.feed.resolve_fill(request_id, snapshot["generation"], snapshot["snapshot_id"], "a",
                                      "buy", shares, limit, "taker", "FOK")

    def test_resolve_returns_committed_receipt_once_without_consuming_again(self):
        first = self.feed.snapshot()
        receipt = self.fill(first)
        remaining = self.feed.snapshot()["legs"][0]["asks"]
        self.assertEqual(self.resolve(first), {"status": "completed", "receipt": receipt})
        self.assertEqual(self.resolve(first, shares="5.0", limit="0.480"), self.resolve(first))
        self.assertEqual(self.feed.snapshot()["legs"][0]["asks"], remaining)
        with self.assertRaisesRegex(ValueError, "reused with different"):
            self.resolve(first, shares="6")
        # A same-process reconnect does not destroy a confirmed receipt.
        self.feed.reset()
        self.assertEqual(self.resolve(first), {"status": "completed", "receipt": receipt})

    async def test_resolve_cancellation_prevents_delayed_ghost_fill(self):
        first = self.feed.snapshot()
        release = asyncio.Event()
        async def delayed_fill():
            await release.wait()
            return self.fill(first)
        delayed = asyncio.create_task(delayed_fill())
        self.assertEqual(self.resolve(first), {"status": "cancelled"})
        self.assertEqual(self.resolve(first), {"status": "cancelled"})
        release.set()
        with self.assertRaisesRegex(ValueError, "was cancelled"):
            await delayed
        self.assertEqual(self.feed.snapshot()["legs"][0]["asks"][0]["size"], "8")
        with self.assertRaisesRegex(ValueError, "reused with different"):
            self.resolve(first, shares="6")
        with self.assertRaisesRegex(ValueError, "reused with different"):
            self.fill(first, shares="6")
        self.feed.reset()
        self.assertEqual(self.resolve(first), {"status": "cancelled"})
        with self.assertRaisesRegex(ValueError, "obsolete generation"):
            self.resolve(first, request_id="unknown-old-order")

    def test_disappeared_quote_is_not_filled_from_historical_snapshot(self):
        first = self.feed.snapshot()
        self.delta(self.base + 1, "3")
        current = self.feed.snapshot()
        receipt = self.fill(first)
        self.assertEqual(receipt["snapshot_id"], first["snapshot_id"])
        self.assertEqual(receipt["execution_snapshot_id"], current["snapshot_id"])
        self.assertEqual(receipt["execution_book"]["asks"], [{"price": "0.48", "size": "3"}])
        self.assertEqual(receipt["status"], "unfilled")
        self.assertEqual(receipt["fills"], [])
        self.assertEqual(self.feed.snapshot()["legs"][0]["asks"], current["legs"][0]["asks"])
        self.delta(self.base, "0")
        self.assertEqual(self.feed.snapshot()["snapshot_id"], current["snapshot_id"])
        self.delta(self.base + 2, "0")
        self.assertEqual(self.fill(first, "gone")["fills"], [])

    def test_consumption_and_retry_do_not_create_liquidity(self):
        first = self.feed.snapshot()
        filled = self.fill(first)
        self.assertEqual(filled["fills"], [{"price": "0.48", "shares": "5", "fee": "0.06240"}])
        self.assertEqual(filled["execution_book"]["asks"], [{"price": "0.48", "size": "8"}])
        self.assertEqual(self.feed.snapshot()["legs"][0]["asks"], [{"price": "0.48", "size": "3"}])
        self.assertEqual(self.fill(first), filled)
        self.assertEqual(self.fill(first, "another")["status"], "unfilled")
        # Unchanged public quantities, including a repeated full verification,
        # cannot replenish liquidity consumed only in our virtual ledger.
        self.full_book("a", self.base + 1)
        self.assertEqual(self.fill(self.feed.snapshot(), "unchanged")["status"], "unfilled")
        self.delta(self.base + 2, "12")
        self.assertEqual(self.feed.snapshot()["legs"][0]["asks"][0]["size"], "7")
        self.assertEqual(self.fill(self.feed.snapshot(), "increased")["status"], "filled")
        with self.assertRaisesRegex(ValueError, "reused with different"):
            self.fill(first, shares="6")

    def test_consumption_survives_reconnect_until_level_removed(self):
        self.fill(self.feed.snapshot())
        self.feed.reset()
        self.feed.online = True
        self.full_book("a", self.base + 1)
        self.full_book("b", self.base + 1)
        self.assertEqual(self.fill(self.feed.snapshot(), "after-reset")["status"], "unfilled")
        self.delta(self.base + 2, "0")
        self.full_book("a", self.base + 3)
        self.assertEqual(self.fill(self.feed.snapshot(), "new-level")["status"], "filled")

    def test_fok_sweeps_depth_or_consumes_nothing(self):
        raw = self.raw_book(size="3")
        raw["asks"].append({"price": ".49", "size": "4"})
        self.feed.apply(raw)
        s = self.feed.snapshot()
        self.assertEqual(self.fill(s, "tight", limit=".48")["status"], "unfilled")
        receipt = self.fill(s, "wide", limit=".49")
        self.assertEqual(receipt["status"], "filled")
        self.assertEqual([f["shares"] for f in receipt["fills"]], ["3", "2"])
        self.assertEqual(self.feed.snapshot()["legs"][0]["asks"], [{"price": "0.49", "size": "2"}])
        with self.assertRaisesRegex(ValueError, "quantity"):
            self.fill(s, "small-sell", side="sell", shares="2", limit=".45")
        with self.assertRaisesRegex(ValueError, "only FOK"):
            self.fill(s, "fak", order_type="FAK")

    def test_missing_exchange_time_requires_full_book(self):
        self.delta(None, "6")
        self.assertIsNone(self.feed.snapshot()["legs"][0]["exchange_ms"])
        self.assertFalse(self.feed.snapshot()["legs"][0]["book_ready"])
        self.delta(self.base + 1, "4")
        self.assertIsNone(self.feed.snapshot()["legs"][0]["exchange_ms"])
        self.full_book("a", self.base + 2)
        self.assertEqual(self.feed.snapshot()["legs"][0]["exchange_ms"], self.base + 2)
        self.assertTrue(self.feed.snapshot()["legs"][0]["book_ready"])

    def test_future_exchange_time_does_not_make_book_ready(self):
        self.full_book("a", self.base + 60_000)
        self.assertFalse(self.feed.snapshot()["legs"][0]["book_ready"])
        with self.assertRaisesRegex(ValueError, "fee not available"):
            self.fill(self.feed.snapshot())

    def test_old_generation_and_old_tick_rejected(self):
        first = self.feed.snapshot()
        self.feed.apply({"event_type": "tick_size_change", "asset_id": "a", "market": "condition-a",
                         "timestamp": str(self.base + 1), "new_tick_size": ".001"})
        with self.assertRaisesRegex(ValueError, "parameters changed"):
            self.fill(first)
        self.feed.reset()
        with self.assertRaisesRegex(ValueError, "snapshot no longer"):
            self.fill(first)

    async def test_tick_change_timestamp_prevents_older_rest_overwrite(self):
        self.feed.apply({"event_type": "tick_size_change", "asset_id": "a", "market": "condition-a",
                         "timestamp": str(self.base + 1), "new_tick_size": ".001"})
        raw = self.raw_book(stamp=self.base)
        async with httpx.AsyncClient(transport=httpx.MockTransport(lambda _: httpx.Response(200, json=raw))) as client:
            self.assertFalse(await self.feed.verify_book(client, self.feed.markets[0]))
        self.assertEqual(self.feed.snapshot()["legs"][0]["tick_size"], "0.001")
        self.feed.apply({"event_type": "tick_size_change", "asset_id": "a", "market": "condition-a",
                         "timestamp": None, "new_tick_size": ".01"})
        self.assertFalse(self.feed.snapshot()["legs"][0]["book_ready"])

    def test_latency_is_live_metadata_and_cleared_on_reconnect(self):
        first = self.feed.snapshot()
        self.assertIsNone(first["ws_rtt_ms"])
        self.feed.ws_rtt_ms = 25
        second = self.feed.snapshot()
        self.assertEqual(second["ws_rtt_ms"], 25)
        self.assertEqual(second["snapshot_id"], first["snapshot_id"])
        self.assertIsNotNone(second["stream_age_ms"])
        self.feed.reset()
        self.assertIsNone(self.feed.snapshot()["ws_rtt_ms"])
        self.assertIsNone(self.feed.snapshot()["stream_age_ms"])

    def test_stale_verification_and_dead_stream_block_execution(self):
        first = self.feed.snapshot()
        self.feed.books["a"].verified_ns -= 3_000_000_000
        with self.assertRaisesRegex(ValueError, "not freshly verified"):
            self.fill(first)
        self.full_book("a", self.base + 1)
        self.feed.last_frame_ns -= 26_000_000_000
        with self.assertRaisesRegex(ValueError, "not freshly verified"):
            self.fill(self.feed.snapshot())

    async def test_rest_verifies_quiet_books_using_request_start_age(self):
        # Quiet books may retain an old exchange timestamp without being stale.
        self.feed.books["a"].verified_ns -= 10_000_000_000
        old_timestamp = self.feed.books["a"].exchange_ms
        raw = self.raw_book(stamp=old_timestamp)
        async with httpx.AsyncClient(transport=httpx.MockTransport(lambda _: httpx.Response(200, json=raw))) as client:
            began = time.monotonic_ns()
            with patch("adapter.time.monotonic_ns", side_effect=[began, began + 400_000_000]):
                self.assertTrue(await self.feed.verify_book(client, self.feed.markets[0]))
            with patch("adapter.time.monotonic_ns", return_value=began + 450_000_000):
                s = self.feed.snapshot()
                self.assertEqual(s["legs"][0]["exchange_ms"], old_timestamp)
                self.assertEqual(s["legs"][0]["verified_age_ms"], 450)
                self.assertTrue(s["legs"][0]["book_ready"])
                self.assertEqual(self.fill(s)["status"], "filled")

    async def test_rest_does_not_overwrite_a_racing_websocket_update(self):
        async def handle(_):
            self.delta(self.base + 1, "2")
            return httpx.Response(200, json=self.raw_book(stamp=self.base + 2, size="99"))
        async with httpx.AsyncClient(transport=httpx.MockTransport(handle)) as client:
            self.assertFalse(await self.feed.verify_book(client, self.feed.markets[0]))
        self.assertEqual(self.feed.snapshot()["legs"][0]["asks"][0]["size"], "2")

    async def test_racing_rest_can_verify_an_exact_streamed_state(self):
        self.feed.books["a"].verified_ns -= 10_000_000_000
        prior = self.feed.books["a"]
        began = time.monotonic_ns()
        async def handle(_):
            self.delta(self.base + 1, "2")
            return httpx.Response(200, json=self.raw_book(stamp=self.base + 1, size="2"))
        async with httpx.AsyncClient(transport=httpx.MockTransport(handle)) as client:
            self.assertTrue(await self.feed.verify_book(client, self.feed.markets[0]))
        self.assertIs(self.feed.books["a"], prior)
        self.assertGreaterEqual(prior.verified_ns, began)
        self.assertEqual(self.feed.snapshot()["legs"][0]["asks"][0]["size"], "2")

    async def test_successful_refresh_clears_transient_verification_error(self):
        cycles = []
        async def handle(request):
            token = request.url.params["token_id"]
            if not cycles and token == "a":
                return httpx.Response(503)
            return httpx.Response(200, json=self.raw_book(token))
        async def pause(_):
            cycles.append(self.feed.snapshot()["feed_error"])
            if len(cycles) == 2:
                raise asyncio.CancelledError()
        async with httpx.AsyncClient(transport=httpx.MockTransport(handle)) as client:
            with patch("adapter.asyncio.sleep", side_effect=pause):
                with self.assertRaises(asyncio.CancelledError):
                    await self.feed.refresh_books(client)
        self.assertIn("503", cycles[0])
        self.assertEqual(cycles[1], "")

    async def test_rest_rejects_wrong_identity_and_older_timestamp(self):
        raw = self.raw_book("b")
        async with httpx.AsyncClient(transport=httpx.MockTransport(lambda _: httpx.Response(200, json=raw))) as client:
            with self.assertRaisesRegex(ValueError, "identity"):
                await self.feed.verify_book(client, self.feed.markets[0])
            raw = self.raw_book(stamp=self.base - 1)
            self.assertFalse(await self.feed.verify_book(client, self.feed.markets[0]))
        self.assertEqual(self.feed.books["a"].exchange_ms, self.base)

    async def test_heartbeat_refreshes_stream_without_changing_book_time(self):
        class FakeWS:
            async def recv(inner):
                if getattr(inner, "sent", False):
                    raise asyncio.CancelledError()
                inner.sent = True
                return "PONG"
        self.feed.last_frame_ns -= 20_000_000_000
        before = self.feed.snapshot()
        with self.assertRaises(asyncio.CancelledError):
            await self.feed.receive(FakeWS())
        after = self.feed.snapshot()
        self.assertLess(after["stream_age_ms"], 1000)
        self.assertEqual(after["legs"][0]["exchange_ms"], before["legs"][0]["exchange_ms"])

    def test_public_trade_is_independent_of_order_book_snapshot(self):
        first = self.feed.snapshot()
        trade = {"event_type": "last_trade_price", "asset_id": "a", "side": "BUY",
                 "market": "condition-a", "price": ".48", "size": "8", "timestamp": str(self.base + 1)}
        self.feed.apply(trade)
        self.feed.apply({**trade, "market": "unrelated"})
        self.feed.apply({**trade, "size": "-1"})
        second = self.feed.snapshot()
        self.assertEqual(second["trades"], [{"token": "a", "side": "BUY", "price": "0.48",
                                             "size": "8", "exchange_ms": self.base + 1}])
        self.assertEqual(second["snapshot_id"], first["snapshot_id"])
        self.feed.reset()
        self.assertEqual(self.feed.snapshot()["trades"], [])

    def test_maker_blocked(self):
        s = self.feed.snapshot()
        with self.assertRaisesRegex(ValueError, "Maker blocked"):
            self.feed.fill("req", s["generation"], s["snapshot_id"], "a", "buy", "5", ".48", "maker")


if __name__ == "__main__":
    unittest.main()
