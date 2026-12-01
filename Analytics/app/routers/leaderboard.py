from datetime import datetime
from typing import List, Optional

from fastapi import APIRouter, Query, status
from pydantic import BaseModel

from app.services.leaderboard import get_luck_leaderboard
from app.services.stream_consumer import get_mongo_db
from app.tasks.leaderboard import recompute_luck_leaderboard_task

router = APIRouter()


class LuckLeaderboardEntry(BaseModel):
    user_id: str
    packs_opened: int
    mythic_count: int
    rare_count: int
    mythic_rate: float
    luck_score: float
    updated_at: Optional[datetime] = None


class RecomputeQueuedResponse(BaseModel):
    task_id: str
    status: str


@router.get("/luck", response_model=List[LuckLeaderboardEntry])
async def read_luck_leaderboard(limit: int = Query(default=20, ge=1, le=100)):
    """Returns pre-aggregated player luck rankings from MongoDB."""
    db = get_mongo_db()
    return get_luck_leaderboard(db, limit=limit)


@router.post(
    "/recompute",
    response_model=RecomputeQueuedResponse,
    status_code=status.HTTP_202_ACCEPTED,
)
async def trigger_leaderboard_recompute():
    """Enqueues an asynchronous Celery task to recompute the luck leaderboard."""
    async_result = recompute_luck_leaderboard_task.delay()
    return RecomputeQueuedResponse(task_id=async_result.id, status="queued")
