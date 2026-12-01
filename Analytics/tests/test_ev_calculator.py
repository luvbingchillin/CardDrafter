from fastapi.testclient import TestClient

from app.main import app
from app.schemas.analytics import PackCardInput
from app.services.ev_calculator import calculate_pack_ev


def test_calculate_pack_ev_empty_pool():
    result = calculate_pack_ev("FDN", [])
    assert result.set_code == "FDN"
    assert result.total_cards_analyzed == 0
    assert result.average_pack_ev == 0.0


def test_calculate_pack_ev_standard_collation_math():
    cards = [
        PackCardInput(scryfall_id="1", name="Mythic A", rarity="mythic", price_usd=40.0),
        PackCardInput(scryfall_id="2", name="Rare A", rarity="rare", price_usd=8.0),
        PackCardInput(scryfall_id="3", name="Uncommon A", rarity="uncommon", price_usd=1.0),
        PackCardInput(scryfall_id="4", name="Common A", rarity="common", price_usd=0.10),
    ]

    result = calculate_pack_ev("FDN", cards)

    # Rare slot: (0.125 * 40) + (0.875 * 8) = 5.0 + 7.0 = 12.0
    # Uncommons: 3 * 1.0 = 3.0
    # Commons: 10 * 0.10 = 1.0
    # Total EV: 16.0
    assert result.total_cards_analyzed == 4
    assert result.mythic_ev == 40.0
    assert result.rare_ev == 8.0
    assert result.uncommon_ev == 1.0
    assert result.common_ev == 0.1
    assert result.average_pack_ev == 16.0


def test_calculate_pack_ev_treats_missing_price_as_zero():
    cards = [
        PackCardInput(scryfall_id="1", name="Priceless Rare", rarity="rare", price_usd=None),
        PackCardInput(scryfall_id="2", name="Priced Rare", rarity="rare", price_usd=4.0),
    ]

    result = calculate_pack_ev("FDN", cards)
    assert result.rare_ev == 2.0


def test_health_and_metrics_endpoints():
    client = TestClient(app)

    health_resp = client.get("/health")
    assert health_resp.status_code == 200
    assert health_resp.json() == {"status": "ok", "service": "analytics"}

    metrics_resp = client.get("/metrics")
    assert metrics_resp.status_code == 200
    assert "cardsim_analytics_pack_events_processed_total" in metrics_resp.text


# TODO(learning-track-C): Add Analytics/tests/test_stream_consumer.py (mocking Redis + MongoDB
# to verify startup PEL recovery and message_id deduplication) and test_leaderboard.py
# (verifying your Binomial Z-score formula and minimum sample size threshold).
