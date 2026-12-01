from datetime import datetime, timezone
from typing import Any

EXPECTED_MYTHIC_RATE = 0.125  # Standard 1-in-8 mythic rate per booster pack


def recompute_luck_leaderboard(db: Any) -> int:
    """
    Aggregates historical pack openings from 'roll_logs' and atomically upserts
    materialized rankings into 'luck_leaderboard' using MongoDB $merge.

    TODO(learning-track-B): Upgrade the baseline 'luck_score' below to a true
    Binomial Z-Score:
        z = (actual_rate - 0.125) / sqrt(0.125 * 0.875 / packs_opened)
    and add a $match stage requiring packs_opened >= 5 so 1-pack outliers do not
    dominate the leaderboard.
    """
    now = datetime.now(timezone.utc)
    pipeline = [
        {"$match": {"user_id": {"$exists": True, "$nin": [None, ""]}}},
        {
            "$project": {
                "user_id": 1,
                "mythic_in_pack": {
                    "$size": {
                        "$filter": {
                            "input": {"$ifNull": ["$rarities", []]},
                            "as": "r",
                            "cond": {"$eq": [{"$toLower": "$$r"}, "mythic"]},
                        }
                    }
                },
                "rare_in_pack": {
                    "$size": {
                        "$filter": {
                            "input": {"$ifNull": ["$rarities", []]},
                            "as": "r",
                            "cond": {"$eq": [{"$toLower": "$$r"}, "rare"]},
                        }
                    }
                },
            }
        },
        {
            "$group": {
                "_id": "$user_id",
                "packs_opened": {"$sum": 1},
                "mythic_count": {"$sum": "$mythic_in_pack"},
                "rare_count": {"$sum": "$rare_in_pack"},
            }
        },
        {
            "$addFields": {
                "user_id": "$_id",
                "mythic_rate": {
                    "$round": [
                        {"$divide": ["$mythic_count", "$packs_opened"]},
                        4,
                    ]
                },
                # Baseline luck delta (percentage points above expected 12.5% mythic rate)
                "luck_score": {
                    "$round": [
                        {
                            "$multiply": [
                                {
                                    "$subtract": [
                                        {"$divide": ["$mythic_count", "$packs_opened"]},
                                        EXPECTED_MYTHIC_RATE,
                                    ]
                                },
                                100.0,
                            ]
                        },
                        2,
                    ]
                },
                "updated_at": now,
            }
        },
        {
            "$merge": {
                "into": "luck_leaderboard",
                "on": "_id",
                "whenMatched": "replace",
                "whenNotMatched": "insert",
            }
        },
    ]

    list(db["roll_logs"].aggregate(pipeline))
    return db["luck_leaderboard"].count_documents({})


def get_luck_leaderboard(db: Any, limit: int = 20) -> list[dict[str, Any]]:
    """Returns top players ordered by luck_score descending."""
    capped_limit = max(1, min(limit, 100))
    cursor = (
        db["luck_leaderboard"]
        .find({}, {"_id": 0})
        .sort([("luck_score", -1), ("packs_opened", -1)])
        .limit(capped_limit)
    )
    return list(cursor)
