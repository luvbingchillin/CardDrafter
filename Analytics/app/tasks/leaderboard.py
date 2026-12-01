import logging

from app.celery_app import celery_app
from app.services.leaderboard import recompute_luck_leaderboard as run_leaderboard_aggregation
from app.services.stream_consumer import get_mongo_db

logger = logging.getLogger(__name__)


@celery_app.task(
    name="app.tasks.leaderboard.recompute_luck_leaderboard",
    bind=True,
    autoretry_for=(Exception,),
    retry_backoff=True,
    retry_backoff_max=60,
    retry_jitter=True,
    max_retries=3,
    soft_time_limit=120,
    time_limit=180,
)
def recompute_luck_leaderboard_task(self) -> dict:
    """
    Production Celery task that recomputes the Luck Leaderboard in MongoDB.
    Uses exponential backoff with jitter, late acks, and soft/hard time limits.
    """
    logger.info("Starting Celery task recompute_luck_leaderboard (attempt %s)", self.request.retries + 1)
    db = get_mongo_db()
    updated_users = run_leaderboard_aggregation(db)
    logger.info("Recomputed luck_leaderboard for %d users", updated_users)
    return {"status": "ok", "updated_users": updated_users}
