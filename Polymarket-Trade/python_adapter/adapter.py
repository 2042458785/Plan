"""Public Polymarket market-data cache and conservative FOK paper fills over MCP."""
from __future__ import annotations

import argparse
import asyncio
from collections import Counter, OrderedDict, deque
from dataclasses import dataclass, field, replace
from decimal import Decimal, ROUND_HALF_UP, localcontext
import json
import hashlib
import logging
import re
import time
from urllib.parse import quote
from uuid import uuid4

import httpx
from mcp.server import MCPServer
from pm_trader.api import GAMMA_BASE, _parse_market
from websockets.asyncio.client import connect

WS = "wss://ws-subscriptions-clob.polymarket.com/ws/market"
CLOB = "https://clob.polymarket.com"
BOOK_VERIFY_MS = 2000
STREAM_TIMEOUT_MS = 25000
SCAN_MARKET_LIMIT = 24
MIN_BUY_NOTIONAL = Decimal(1)
LOG = logging.getLogger("taker.market")
ONE = Decimal(1)
ZERO = Decimal(0)
FEE_PRECISION = Decimal("0.00001")
MAKER_BLOCKED = "[ERROR] Maker blocked: paper-trader does not simulate FIFO queue"


def decimal(value: object) -> Decimal:
    if not isinstance(value, (str, int, Decimal)):
        raise ValueError("invalid decimal")
    result = Decimal(value)
    if not result.is_finite():
        raise ValueError("non-finite decimal")
    return result


def text(value: Decimal) -> str:
    return format(value, "f")


def millis(value: object) -> int | None:
    if isinstance(value, (str, int)) and str(value).isascii() and str(value).isdigit():
        stamp = int(value)
        if 0 < stamp < 10**14:
            return stamp
    return None


@dataclass(frozen=True)
class Market:
    slug: str
    outcome: str
    token: str
    condition: str
    tick: Decimal
    minimum: Decimal
    rate: Decimal | None
    accepting: bool
    payout: Decimal | None = None
    rules: str = "fixture-v1"


def parse_market(raw: dict, slug: str, outcome: str) -> Market:
    market = _parse_market({key: raw.get(key) for key in ("slug", "conditionId", "outcomes", "clobTokenIds")})
    tokens = [entry["token_id"] for entry in market.tokens]
    outcomes = market.outcomes
    if raw.get("slug") != slug or set(outcomes) != {"Yes", "No"} or len(tokens) != 2 or len(outcomes) != 2:
        raise ValueError("expected a binary market with distinct Yes and No tokens")
    index = outcomes.index(outcome)
    # The pinned parser resolves market identity. Numeric execution parameters
    # are taken from the raw JSON decoded with Decimal.
    condition = market.condition_id
    if not condition or not tokens[index] or tokens[0] == tokens[1]:
        raise ValueError("invalid market identity")
    rate = None
    schedule = raw.get("feeSchedule")
    if raw.get("feesEnabled") is False:
        rate = ZERO
    elif raw.get("feesEnabled") is True and isinstance(schedule, dict) and schedule.get("exponent") == 1:
        rate = decimal(schedule["rate"])
        if not ZERO < rate < ONE:
            rate = None
    closed = raw.get("closed") is True
    payout = None
    if closed and str(raw.get("umaResolutionStatus", "")).lower() == "resolved":
        prices = [decimal(value) for value in json.loads(raw["outcomePrices"])]
        if len(prices) == 2 and sum(prices) == ONE and prices[0] in (ZERO, ONE, Decimal("0.5")):
            payout = prices[index]
    rules = hashlib.sha256(json.dumps([
        str(raw.get(key, "")) for key in ("question", "description", "resolutionSource", "endDate")
    ], ensure_ascii=False).encode()).hexdigest()
    return Market(slug, outcome, str(tokens[index]), condition,
                  decimal(raw["orderPriceMinTickSize"]), decimal(raw["orderMinSize"]),
                  rate, raw.get("acceptingOrders") is True and not closed, payout, rules)


async def markets(client: httpx.AsyncClient, selections: list[tuple[str, str]]) -> list[Market]:
    async def get(slug: str, outcome: str) -> Market:
        response = await client.get(f"{GAMMA_BASE}/markets/slug/{quote(slug, safe='')}")
        response.raise_for_status()
        return parse_market(json.loads(response.content, parse_float=Decimal), slug, outcome)

    result = await asyncio.gather(*(get(slug, outcome) for slug, outcome in selections))
    if result[0].token == result[1].token or result[0].condition == result[1].condition:
        raise ValueError("expected two different markets")
    return list(result)


def scan_pairs(rows: object) -> list[tuple[Market, Market]]:
    """Admit only unambiguous binary outcomes from one Gamma market row."""
    if not isinstance(rows, list):
        raise ValueError("unexpected market listing response")
    pairs = []
    for row in rows:
        if not isinstance(row, dict):
            continue
        slug, condition = row.get("slug"), row.get("conditionId")
        if not isinstance(slug, str) or not re.fullmatch(r"[a-z0-9][a-z0-9-]{0,249}", slug):
            continue
        if not isinstance(condition, str) or not re.fullmatch(r"0x[0-9a-fA-F]{64}", condition):
            continue
        try:
            outcomes, ids = (json.loads(item) if isinstance(item, str) else item
                             for item in (row.get("outcomes"), row.get("clobTokenIds")))
            if (not isinstance(outcomes, list) or len(outcomes) != 2
                    or set(outcomes) != {"Yes", "No"} or not isinstance(ids, list) or len(ids) != 2
                    or any(not re.fullmatch(r"[1-9][0-9]{0,77}", str(token)) for token in ids)):
                continue
            yes, no = (parse_market(row, slug, outcome) for outcome in ("Yes", "No"))
        except (ValueError, TypeError, KeyError, IndexError, ArithmeticError):
            continue
        tradable = (row.get("active") is True and row.get("enableOrderBook") is True
                    and yes.accepting and yes.rate is not None and ZERO < yes.tick < ONE
                    and yes.minimum > ZERO and row.get("version") != "v2")
        pairs.append((replace(yes, accepting=tradable), replace(no, accepting=tradable)))
    slugs = Counter(pair[0].slug for pair in pairs)
    conditions = Counter(pair[0].condition for pair in pairs)
    tokens = Counter(m.token for pair in pairs for m in pair)
    return [pair for pair in pairs if slugs[pair[0].slug] == 1 and conditions[pair[0].condition] == 1
            and all(tokens[m.token] == 1 for m in pair)]


def notional_priority(value: object, shares: Decimal) -> int:
    """Rank only discovery. Outcome prices never authorize a fill."""
    try:
        prices = json.loads(value, parse_float=Decimal) if isinstance(value, str) else value
        if not isinstance(prices, list) or len(prices) != 2:
            return 1
        numbers = [decimal(price) for price in prices]
        if not all(ZERO <= price <= ONE for price in numbers):
            return 1
        return 0 if min(numbers) * shares >= MIN_BUY_NOTIONAL else 2
    except (ValueError, TypeError, ArithmeticError):
        return 1


async def discover_markets(client: httpx.AsyncClient, shares: Decimal, recovery: str = "") -> list[Market]:
    response = await client.get(f"{GAMMA_BASE}/markets", params={
        "active": "true", "closed": "false", "order": "volume24hr,liquidityNum", "ascending": "false", "limit": 100,
    })
    response.raise_for_status()
    rows = json.loads(response.content, parse_float=Decimal)
    pairs = [pair for pair in scan_pairs(rows) if pair[0].accepting]
    estimates = {row.get("slug"): row.get("outcomePrices") for row in rows
                 if isinstance(row, dict) and isinstance(row.get("slug"), str)}
    # Stable sort so Gamma's recent activity and liquidity break ties.
    pairs.sort(key=lambda pair: (notional_priority(estimates.get(pair[0].slug), shares), pair[0].rate))
    if recovery:
        response = await client.get(f"{GAMMA_BASE}/markets/slug/{quote(recovery, safe='')}")
        response.raise_for_status()
        pinned = scan_pairs([json.loads(response.content, parse_float=Decimal)])
        if len(pinned) != 1 or pinned[0][0].slug != recovery:
            raise ValueError("pinned complete set unavailable")
        condition, tokens = pinned[0][0].condition, {leg.token for leg in pinned[0]}
        pairs = pinned + [pair for pair in pairs if pair[0].slug != recovery and pair[0].condition != condition
                          and tokens.isdisjoint(leg.token for leg in pair)]
    return [market for pair in pairs[:SCAN_MARKET_LIMIT] for market in pair]


@dataclass
class Book:
    asks: dict[Decimal, Decimal] = field(default_factory=dict)
    bids: dict[Decimal, Decimal] = field(default_factory=dict)
    exchange_ms: int | None = None
    last_exchange_ms: int | None = None
    received_ns: int = 0
    tick: Decimal | None = None
    needs_full_book: bool = False
    verified_ns: int = 0
    verification_batch: str = ""


def update_level(levels: dict[Decimal, Decimal], item: dict) -> None:
    price, size = decimal(item["price"]), decimal(item["size"])
    if not ZERO < price < ONE or size < ZERO:
        raise ValueError("invalid book level")
    if size:
        levels[price] = size
    else:
        levels.pop(price, None)


class Feed:
    def __init__(self, selections: list[tuple[str, str]], scan_shares: Decimal | None = None, recovery: str = ""):
        self.selections = selections
        self.scan_shares = scan_shares
        self.recovery = recovery
        self.markets: list[Market] = []
        self.books: dict[str, Book] = {}
        self.generation = ""
        self.online = False
        self.ws_rtt_ms: int | None = None
        self.trades: deque[dict] = deque(maxlen=16)
        self.last_error = ""
        self.closed_conditions: set[str] = set()
        self.revision = ""
        self.history: OrderedDict[str, dict] = OrderedDict()
        self.last_frame_ns = 0
        self.book_versions: dict[str, int] = {}
        # Paper fills never change the public book. Keep their reservations across
        # identical snapshots/reconnects; only removal of a public level clears it.
        self.consumed: dict[tuple[str, str, Decimal], Decimal] = {}
        self.receipts: dict[str, tuple[tuple, dict]] = {}
        self.cancelled: dict[str, tuple] = {}

    def reset(self) -> None:
        self.online = False
        self.ws_rtt_ms = None
        self.trades.clear()
        self.books.clear()
        self.closed_conditions.clear()
        self.history.clear()
        self.last_frame_ns = 0
        self.book_versions.clear()
        self.generation = uuid4().hex
        self.revision = uuid4().hex

    def change(self) -> None:
        self.revision = uuid4().hex

    def apply(self, message: dict) -> None:
        self.last_frame_ns = time.monotonic_ns()
        kind = message.get("event_type")
        if kind == "last_trade_price":
            self.record_trade(message)
            return
        if kind not in ("book", "price_change", "tick_size_change", "market_resolved"):
            return
        stamp = millis(message.get("timestamp"))
        if stamp is not None and stamp > time.time_ns() // 1_000_000 + 5000:
            stamp = None
        seen = time.monotonic_ns()
        by_token = {market.token: market for market in self.markets}
        if kind == "market_resolved":
            condition = message.get("market")
            if isinstance(condition, str):
                self.closed_conditions.add(condition)
            self.markets = [Market(m.slug, m.outcome, m.token, m.condition, m.tick, m.minimum, m.rate, False, m.payout, m.rules)
                            if m.condition == condition else m for m in self.markets]
            self.change()
            return
        if kind == "price_change":
            for item in message["price_changes"]:
                token = str(item["asset_id"])
                book = self.books.get(token)
                if book is None:
                    continue
                if message.get("market") != by_token[token].condition:
                    raise ValueError("price change condition does not match token")
                if stamp is not None and book.last_exchange_ms is not None and stamp < book.last_exchange_ms:
                    continue
                side = item["side"]
                if side not in ("BUY", "SELL"):
                    raise ValueError("invalid price change side")
                update_level(book.bids if side == "BUY" else book.asks, item)
                self.prune_consumed(token, book)
                self.book_versions[token] = self.book_versions.get(token, 0) + 1
                self.touch(book, stamp, seen)
            return
        token = str(message["asset_id"])
        market = by_token.get(token)
        if market is None:
            return
        if message.get("market") != market.condition:
            raise ValueError("book condition does not match token")
        prior = self.books.get(token)
        if stamp is not None and prior and prior.last_exchange_ms is not None and stamp < prior.last_exchange_ms:
            return
        if kind == "tick_size_change":
            if prior is not None:
                prior.tick = decimal(message["new_tick_size"])
                self.book_versions[token] = self.book_versions.get(token, 0) + 1
                self.touch(prior, stamp, seen)
            return
        book = Book(tick=prior.tick if prior else None, verified_ns=seen if stamp is not None else 0)
        for key, levels in (("bids", book.bids), ("asks", book.asks)):
            for item in message[key]:
                update_level(levels, item)
        self.books[token] = book
        self.prune_consumed(token, book)
        self.book_versions[token] = self.book_versions.get(token, 0) + 1
        self.touch(book, stamp, seen)

    def prune_consumed(self, token: str, book: Book) -> None:
        for key in list(self.consumed):
            asset, side, price = key
            if asset == token and price not in (book.asks if side == "buy" else book.bids):
                del self.consumed[key]

    def available(self, token: str, side: str, levels: dict[Decimal, Decimal]) -> dict[Decimal, Decimal]:
        return {price: remaining for price, size in levels.items()
                if (remaining := max(ZERO, size - self.consumed.get((token, side, price), ZERO))) > ZERO}

    def record_trade(self, message: dict) -> None:
        token = str(message.get("asset_id", ""))
        side = message.get("side")
        if side not in ("BUY", "SELL") or not any(m.token == token and m.condition == message.get("market")
                                                   for m in self.markets):
            return
        stamp = millis(message.get("timestamp"))
        try:
            price = decimal(message.get("price"))
            size = decimal(message.get("size")) if message.get("size") is not None else None
        except (ValueError, ArithmeticError):
            return
        if stamp is None or not ZERO < price < ONE or (size is not None and size <= ZERO):
            return
        self.trades.appendleft({"token": token, "side": side, "price": text(price),
                                "size": text(size) if size is not None else None, "exchange_ms": stamp})

    def touch(self, book: Book, stamp: int | None, seen: int) -> None:
        if stamp is None:
            book.needs_full_book = True
        else:
            book.last_exchange_ms = stamp
        book.exchange_ms = None if book.needs_full_book else stamp
        book.received_ns = seen
        book.verification_batch = ""
        self.change()

    def snapshot(self, market_slug: str = "", *, scan: bool = False) -> dict:
        snapshot_id = self.revision + (f"/{market_slug}" if market_slug else "")
        if snapshot_id not in self.history:
            legs = []
            for market in self.markets:
                if market_slug and market.slug != market_slug:
                    continue
                book = self.books.get(market.token)
                tick = book.tick if book and book.tick is not None else market.tick
                leg = {"slug": market.slug, "outcome": market.outcome, "token": market.token,
                       "condition_id": market.condition, "rules_fingerprint": market.rules,
                       "verification_batch": book.verification_batch if book else "",
                       "exchange_ms": book.exchange_ms if book else None, "tick_size": text(tick),
                       "min_order_size": text(market.minimum), "fee_rate": text(market.rate) if market.rate is not None else None,
                       "accepting": market.accepting, "payout": text(market.payout) if market.payout is not None else None,
                       "book_ready": bool(book and not book.needs_full_book and book.verified_ns and book.exchange_ms)}
                legs.append(leg)
            record = {"generation": self.generation, "snapshot_id": snapshot_id, "legs": legs}
            self.history[snapshot_id] = record
            if len(self.history) > 64:
                self.history.popitem(last=False)
        record = self.history[snapshot_id]
        now = time.monotonic_ns()
        legs = []
        for leg in record["legs"]:
            token = leg["token"]
            book = self.books.get(token)
            legs.append({**leg,
                         "receive_age_ms": (now - book.received_ns) // 1_000_000 if book and book.received_ns else None,
                         "verified_age_ms": (now - book.verified_ns) // 1_000_000 if book and book.verified_ns else None,
                         "asks": self.levels(self.available(token, "buy", book.asks), shares=self.scan_shares if scan else None)
                         if book else [],
                         "bids": self.levels(self.available(token, "sell", book.bids), reverse=True) if book and not scan else []})
        tokens = {leg["token"] for leg in legs}
        return {**record, "ws_ok": self.online, "ws_rtt_ms": self.ws_rtt_ms, "feed_error": self.last_error,
                "stream_age_ms": (now - self.last_frame_ns) // 1_000_000 if self.last_frame_ns else None,
                "trades": [] if scan else [trade for trade in self.trades if trade["token"] in tokens], "legs": legs}

    @staticmethod
    def levels(levels: dict[Decimal, Decimal], reverse: bool = False,
               shares: Decimal | None = None) -> list[dict]:
        rows = []
        for price in sorted(levels, reverse=reverse):
            size = levels[price]
            rows.append({"price": text(price), "size": text(size)})
            if shares is not None:
                shares -= size
                if shares <= ZERO:
                    break
        return rows

    @staticmethod
    def order_signature(request_id: str, generation: str, snapshot_id: str, token: str,
                        side: str, shares: str, limit: str, intent: str, order_type: str) -> tuple:
        if intent != "taker":
            raise ValueError(MAKER_BLOCKED)
        if order_type not in ("", "FOK"):
            raise ValueError("only FOK paper orders are supported")
        if not request_id:
            raise ValueError("request_id is required")
        quantity, bound = decimal(shares), decimal(limit)
        if not generation or not snapshot_id or not token or side not in ("buy", "sell"):
            raise ValueError("invalid order identity or side")
        if quantity <= ZERO or not ZERO < bound < ONE:
            raise ValueError("invalid quantity or price limit")
        return generation, snapshot_id, token, side, quantity, bound, intent, "FOK"

    def resolve_fill(self, request_id: str, generation: str, snapshot_id: str, token: str,
                     side: str, shares: str, limit: str, intent: str, order_type: str = "FOK") -> dict:
        """Atomically return a committed receipt or prohibit a delayed paper fill."""
        signature = self.order_signature(request_id, generation, snapshot_id, token,
                                         side, shares, limit, intent, order_type)
        if request_id in self.receipts:
            prior, receipt = self.receipts[request_id]
            if signature != prior:
                raise ValueError("request_id reused with different order")
            return {"status": "completed", "receipt": receipt}
        if request_id in self.cancelled:
            if signature != self.cancelled[request_id]:
                raise ValueError("request_id reused with different order")
            return {"status": "cancelled"}
        if generation != self.generation:
            raise ValueError("order outcome unknown for obsolete generation")
        # No await between checking receipts and recording this tombstone.
        # A delayed simulate_fill must check it before consuming any depth.
        self.cancelled[request_id] = signature
        return {"status": "cancelled"}

    @staticmethod
    def pair_batch(legs: list[dict], market: Market, *, fresh: bool = False) -> str:
        pair = [leg for leg in legs if leg["slug"] == market.slug]
        if (len(pair) != 2 or {leg["outcome"] for leg in pair} != {"Yes", "No"}
                or len({leg["token"] for leg in pair}) != 2 or market.token not in {leg["token"] for leg in pair}
                or not all(leg["condition_id"] == market.condition and leg["accepting"] and leg["book_ready"] for leg in pair)):
            return ""
        if fresh and not all(leg["verified_age_ms"] is not None and 0 <= leg["verified_age_ms"] <= BOOK_VERIFY_MS
                             for leg in pair):
            return ""
        batch = pair[0]["verification_batch"]
        return batch if batch == pair[1]["verification_batch"] else ""

    def fill(self, request_id: str, generation: str, snapshot_id: str, token: str,
             side: str, shares: str, limit: str, intent: str, order_type: str = "FOK") -> dict:
        signature = self.order_signature(request_id, generation, snapshot_id, token,
                                         side, shares, limit, intent, order_type)
        if request_id in self.receipts:
            prior, receipt = self.receipts[request_id]
            if signature != prior:
                raise ValueError("request_id reused with different order")
            return receipt
        if request_id in self.cancelled:
            if signature != self.cancelled[request_id]:
                raise ValueError("request_id reused with different order")
            raise ValueError("paper order was cancelled")
        if not self.online or generation != self.generation or snapshot_id not in self.history:
            raise ValueError("snapshot no longer available")
        record = self.history[snapshot_id]
        leg = next((value for value in record["legs"] if value["token"] == token), None)
        current = next((value for value in self.markets if value.token == token), None)
        if not leg or not current or not current.accepting or leg["fee_rate"] is None or leg["exchange_ms"] is None:
            raise ValueError("market or fee not available")
        current_book = self.books.get(token)
        current_tick = current_book.tick if current_book and current_book.tick is not None else current.tick
        if decimal(leg["tick_size"]) != current_tick or decimal(leg["min_order_size"]) != current.minimum or decimal(leg["fee_rate"]) != current.rate or leg["rules_fingerprint"] != current.rules:
            raise ValueError("market parameters changed after snapshot")
        execution = self.snapshot(current.slug if self.scan_shares is not None else "")
        execution_leg = next(value for value in execution["legs"] if value["token"] == token)
        stream_age = execution["stream_age_ms"]
        verified_age = execution_leg["verified_age_ms"]
        if (stream_age is None or stream_age > STREAM_TIMEOUT_MS or not execution_leg["book_ready"]
                or verified_age is None or verified_age > BOOK_VERIFY_MS):
            raise ValueError("current order book is not freshly verified")
        if self.scan_shares is not None and side == "buy":
            batch = self.pair_batch(record["legs"], current)
            if not batch or batch != self.pair_batch(execution["legs"], current, fresh=True):
                raise ValueError("scan buy requires unchanged same-batch books for both outcomes")
        with localcontext() as ctx:
            ctx.prec = 80
            quantity, bound, rate = decimal(shares), decimal(limit), decimal(leg["fee_rate"])
            if not ZERO < quantity or quantity < current.minimum or not ZERO < bound < ONE or bound % current_tick:
                raise ValueError("invalid quantity or price limit")
            if side not in ("buy", "sell"):
                raise ValueError("invalid side")
            remaining, fills = quantity, []
            for level in execution_leg["asks" if side == "buy" else "bids"]:
                price = decimal(level["price"])
                if (side == "buy" and price > bound) or (side == "sell" and price < bound):
                    break
                if price % current_tick:
                    raise ValueError("off-tick book level")
                amount = min(remaining, decimal(level["size"]))
                fee = (amount * rate * price * (ONE - price)).quantize(FEE_PRECISION, rounding=ROUND_HALF_UP)
                fills.append({"price": text(price), "shares": text(amount), "fee": text(fee)})
                remaining -= amount
                if not remaining:
                    break
            # A FOK paper order either reserves the complete requested depth or
            # consumes nothing. No partial fill is fabricated from a stale quote.
            if remaining:
                fills = []
            else:
                if side == "buy" and sum(decimal(f["price"]) * decimal(f["shares"]) for f in fills) < MIN_BUY_NOTIONAL:
                    raise ValueError("market buy notional below one dollar minimum")
                for fill in fills:
                    key = (token, side, decimal(fill["price"]))
                    self.consumed[key] = self.consumed.get(key, ZERO) + decimal(fill["shares"])
                self.change()
            receipt = {"request_id": request_id, "generation": generation, "snapshot_id": snapshot_id,
                       "execution_snapshot_id": execution["snapshot_id"], "execution_book": execution_leg,
                       "token": token, "side": side, "status": "unfilled" if remaining else "filled", "fills": fills}
            self.receipts[request_id] = (signature, receipt)
            return receipt

    async def stream(self, client: httpx.AsyncClient) -> None:
        self.reset()
        if self.scan_shares is None:
            self.markets = await markets(client, self.selections)
        else:
            if self.markets:
                # Keep in-flight market identities subscribed after a WS reset.
                self.markets = await self.refresh_scan_markets(client)
            if not self.markets or (not self.recovery and not any(m.accepting for m in self.markets)):
                self.markets = await discover_markets(client, self.scan_shares, self.recovery)
        self.change()
        if not any(market.accepting for market in self.markets):
            await asyncio.sleep(15)
            return
        async with connect(WS, ping_interval=None, open_timeout=8, close_timeout=2, proxy=None) as ws:
            await ws.send(json.dumps({"type": "market", "assets_ids": [m.token for m in self.markets],
                                      "custom_feature_enabled": True}))
            self.online = True
            self.last_error = ""
            tasks = [
                asyncio.create_task(self.receive(ws)),
                asyncio.create_task(self.refresh(client)),
                asyncio.create_task(self.refresh_books(client)),
                asyncio.create_task(self.measure_rtt(ws)),
            ]
            try:
                await asyncio.gather(*tasks)
            finally:
                for task in tasks:
                    task.cancel()
                await asyncio.gather(*tasks, return_exceptions=True)

    async def measure_rtt(self, ws) -> None:
        while True:
            # Protocol-level pings have a unique payload, independent of the text heartbeat.
            pong = await ws.ping()
            try:
                latency = await asyncio.wait_for(asyncio.shield(pong), timeout=3)
            except asyncio.TimeoutError:
                self.ws_rtt_ms = None
                # Keep at most one unanswered latency probe per connection.
                await pong
            else:
                self.ws_rtt_ms = round(latency * 1000)
            self.last_frame_ns = time.monotonic_ns()
            await asyncio.sleep(10)

    async def receive(self, ws) -> None:
        last_frame = last_ping = time.monotonic()
        while True:
            try:
                payload = await asyncio.wait_for(ws.recv(), 1)
            except asyncio.TimeoutError:
                payload = None
            now = time.monotonic()
            if now - last_ping >= 10:
                await ws.send("PING")
                last_ping = now
            if payload is None:
                if now - last_frame > 25:
                    raise TimeoutError("market WebSocket heartbeat expired")
                continue
            last_frame = now
            self.last_frame_ns = time.monotonic_ns()
            if payload == "PONG":
                continue
            data = json.loads(payload, parse_float=Decimal)
            for event in data if isinstance(data, list) else [data]:
                if isinstance(event, dict):
                    self.apply(event)

    async def verify_book(self, client: httpx.AsyncClient, market: Market) -> bool:
        """Confirm a complete public book without racing newer streamed updates."""
        generation = self.generation
        version = self.book_versions.get(market.token, 0)
        started = time.monotonic_ns()
        response = await client.get(f"{CLOB}/book", params={"token_id": market.token}, timeout=2)
        response.raise_for_status()
        return self.accept_rest_book(market, json.loads(response.content, parse_float=Decimal), generation, version, started)

    def accept_rest_book(self, market: Market, raw: dict, generation: str, version: int, started: int) -> bool:
        if str(raw.get("asset_id", "")) != market.token or raw.get("market") != market.condition:
            raise ValueError("REST book identity does not match selected market")
        stamp = millis(raw.get("timestamp"))
        if stamp is None or stamp > time.time_ns() // 1_000_000 + 5000:
            raise ValueError("invalid REST book timestamp")
        tick, minimum = decimal(raw["tick_size"]), decimal(raw["min_order_size"])
        if not ZERO < tick < ONE or minimum != market.minimum:
            raise ValueError("REST book parameters do not match market")
        book = Book(tick=tick, verified_ns=started)
        for side, levels in (("asks", book.asks), ("bids", book.bids)):
            for item in raw[side]:
                update_level(levels, item)
        # No await between these guards and publication.
        if generation != self.generation:
            return False
        current = next((m for m in self.markets if m.token == market.token), None)
        if current != market:
            return False
        prior = self.books.get(market.token)
        if version != self.book_versions.get(market.token, 0):
            # A racing response may verify an identical full state, but must
            # never replace a streamed update (including equal timestamps).
            if (prior and not prior.needs_full_book and prior.exchange_ms is not None
                    and stamp == prior.exchange_ms and tick == (prior.tick or market.tick)
                    and book.asks == prior.asks and book.bids == prior.bids):
                prior.verified_ns = max(prior.verified_ns, started)
                return True
            return False
        if prior and prior.last_exchange_ms is not None and stamp < prior.last_exchange_ms:
            return False
        self.books[market.token] = book
        self.prune_consumed(market.token, book)
        self.book_versions[market.token] = version + 1
        self.touch(book, stamp, time.monotonic_ns())
        return True

    async def verify_scan_books(self, client: httpx.AsyncClient) -> str:
        active = {m.token: m for m in self.markets if m.accepting}
        if not active:
            return ""
        generation = self.generation
        versions = {token: self.book_versions.get(token, 0) for token in active}
        started = time.monotonic_ns()
        response = await client.post(f"{CLOB}/books", json=[{"token_id": token} for token in active], timeout=2)
        response.raise_for_status()
        rows = json.loads(response.content, parse_float=Decimal)
        if not isinstance(rows, list):
            raise ValueError("invalid batch book response")
        found: dict[str, dict] = {}
        counts: Counter[str] = Counter()
        for row in rows:
            if isinstance(row, dict) and (token := str(row.get("asset_id", ""))) in active:
                counts[token] += 1
                found[token] = row
        invalid = 0
        batch = uuid4().hex
        verified = False
        for token, market in active.items():
            if counts[token] != 1:
                invalid += 1
                continue
            try:
                if self.accept_rest_book(market, found[token], generation, versions[token], started):
                    self.books[token].verification_batch = batch
                    verified = True
            except (ValueError, KeyError, TypeError, ArithmeticError):
                invalid += 1
        if verified:
            # Exact REST confirmations of newer WebSocket books can update
            # their verification without otherwise changing the revision.
            self.change()
        return f"book verification: {invalid} missing or invalid books" if invalid else ""

    async def refresh_books(self, client: httpx.AsyncClient) -> None:
        async def verify(market: Market) -> str:
            try:
                await self.verify_book(client, market)
                return ""
            except (ValueError, KeyError, TypeError, ArithmeticError, httpx.HTTPError) as exc:
                # Keep the WS session alive. Its old verification expires after
                # two seconds, so a failed refresh cannot authorize an order.
                return "book verification: " + (str(exc)[:200] or type(exc).__name__)

        while True:
            started = time.monotonic()
            if self.scan_shares is not None:
                try:
                    self.last_error = await self.verify_scan_books(client)
                except (ValueError, KeyError, TypeError, ArithmeticError, httpx.HTTPError) as exc:
                    self.last_error = "book verification: " + (str(exc)[:200] or type(exc).__name__)
            else:
                errors = await asyncio.gather(*(verify(m) for m in self.markets if m.accepting))
                self.last_error = " | ".join(error for error in errors if error)
            await asyncio.sleep(max(0, 1 - (time.monotonic() - started)))

    async def refresh_scan_markets(self, client: httpx.AsyncClient) -> list[Market]:
        conditions = sorted({market.condition for market in self.markets})
        params = [("closed", "any"), ("limit", str(len(conditions)))]
        params.extend(("condition_ids", condition) for condition in conditions)
        response = await client.get(f"{GAMMA_BASE}/markets", params=params)
        response.raise_for_status()
        pairs = scan_pairs(json.loads(response.content, parse_float=Decimal))
        updated = {market.token: market for pair in pairs for market in pair}
        result = []
        for old in self.markets:
            new = updated.get(old.token)
            if new is None or (old.slug, old.condition, old.outcome) != (new.slug, new.condition, new.outcome):
                new = replace(old, accepting=False)
            result.append(new)
        return result

    async def refresh(self, client: httpx.AsyncClient) -> None:
        while True:
            await asyncio.sleep(15)
            updated = await (self.refresh_scan_markets(client) if self.scan_shares is not None else markets(client, self.selections))
            if [m.token for m in updated] != [m.token for m in self.markets]:
                raise ValueError("market token changed")
            updated = [Market(m.slug, m.outcome, m.token, m.condition, m.tick, m.minimum, m.rate, False, m.payout, m.rules)
                       if m.condition in self.closed_conditions else m for m in updated]
            if updated != self.markets:
                self.markets = updated
                self.change()

    async def run(self) -> None:
        async with httpx.AsyncClient(timeout=8) as client:
            while True:
                try:
                    await self.stream(client)
                except Exception as exc:
                    self.last_error = str(exc)[:240] or type(exc).__name__
                    LOG.warning("market feed disconnected: %s", exc)
                finally:
                    self.reset()
                await asyncio.sleep(1)

    async def fixture(self) -> None:
        self.reset()
        selections = self.selections
        if self.scan_shares is not None:
            selections = [(slug, outcome) for slug in ("fixture-no-spread", "fixture-complete-set")
                          for outcome in ("Yes", "No")]
        self.markets = [Market(slug, outcome, f"fixture-{i}", f"condition-{i}" if self.scan_shares is None else f"condition-{slug}",
                               Decimal("0.01"), Decimal(5), Decimal("0.05"), True)
                        for i, (slug, outcome) in enumerate(selections)]
        sizes = [100, 35, 95, 160, 240, 66, 80, 137, 210, 85, 260, 100, 320, 125, 420, 170, 155, 225, 310, 500]
        asks = [{"price": text(Decimal(48+i).scaleb(-2)), "size": str(q)} for i, q in enumerate(sizes)]
        bids = [{"price": text(Decimal(45-i).scaleb(-2)), "size": str(q if i == 0 else q+24)}
                for i, q in enumerate(sizes)]
        self.online = True
        while True:
            stamp = time.time_ns() // 1_000_000
            batch = uuid4().hex if self.scan_shares is not None else ""
            for market in self.markets:
                if self.scan_shares is not None:
                    if market.slug == "fixture-complete-set":
                        asks = [{"price": "0.48", "size": text(self.scan_shares)}, {"price": "0.55", "size": "400"}]
                    else:
                        asks = [{"price": "0.52", "size": "400"}]
                self.apply({"event_type": "book", "asset_id": market.token, "market": market.condition,
                            "timestamp": str(stamp), "asks": asks, "bids": bids})
                self.books[market.token].verification_batch = batch
            await asyncio.sleep(0.1)


async def serve(args) -> None:
    feed = Feed([] if args.scan else [(args.a, args.outcome_a), (args.b, args.outcome_b)], args.scan_shares,
                args.scan_recovery_market)
    server = MCPServer("polymarket-taker-paper")

    @server.tool()
    async def get_pair_snapshot(market_slug: str = "") -> dict:
        if args.scan and not market_slug:
            raise ValueError("market_slug is required in scan mode")
        return feed.snapshot(market_slug if args.scan else "")

    @server.tool()
    async def get_scan_snapshot() -> dict:
        if not args.scan:
            raise ValueError("scan mode is disabled")
        return feed.snapshot(scan=True)

    @server.tool()
    async def simulate_fill(request_id: str, generation: str, snapshot_id: str, token: str,
                      side: str, shares: str, limit: str, intent: str, order_type: str = "FOK") -> dict:
        if args.miss_b and token == "fixture-1" and side == "buy":
            await asyncio.sleep(1)
        return feed.fill(request_id, generation, snapshot_id, token, side, shares, limit, intent, order_type)

    @server.tool()
    async def resolve_fill(request_id: str, generation: str, snapshot_id: str, token: str,
                           side: str, shares: str, limit: str, intent: str, order_type: str = "FOK") -> dict:
        return feed.resolve_fill(request_id, generation, snapshot_id, token, side, shares, limit, intent, order_type)

    task = asyncio.create_task(feed.fixture() if args.fixture else feed.run())
    try:
        await server.run_stdio_async()
    finally:
        task.cancel()
        await asyncio.gather(task, return_exceptions=True)


if __name__ == "__main__":
    parser = argparse.ArgumentParser()
    parser.add_argument("--a")
    parser.add_argument("--b")
    parser.add_argument("--outcome-a", choices=("Yes", "No"))
    parser.add_argument("--outcome-b", choices=("Yes", "No"))
    parser.add_argument("--scan", action="store_true")
    parser.add_argument("--scan-shares")
    parser.add_argument("--scan-recovery-market", default="")
    parser.add_argument("--fixture", action="store_true")
    parser.add_argument("--miss-b", action="store_true")
    logging.basicConfig(level=logging.WARNING)
    args = parser.parse_args()
    if args.scan:
        if not args.scan_shares or args.miss_b or any((args.a, args.b, args.outcome_a, args.outcome_b)):
            parser.error("--scan requires --scan-shares and does not take a fixed pair or --miss-b")
        try:
            args.scan_shares = decimal(args.scan_shares)
            if args.scan_shares <= ZERO:
                raise ValueError("scan shares must be positive")
        except (ValueError, ArithmeticError) as exc:
            parser.error(str(exc))
        if args.scan_recovery_market and not re.fullmatch(r"[a-z0-9][a-z0-9-]{0,249}", args.scan_recovery_market):
            parser.error("invalid scan recovery market")
    elif args.scan_shares is not None or args.scan_recovery_market or not all((args.a, args.b, args.outcome_a, args.outcome_b)):
        parser.error("provide --a, --b, --outcome-a and --outcome-b for a fixed pair")
    asyncio.run(serve(args))
