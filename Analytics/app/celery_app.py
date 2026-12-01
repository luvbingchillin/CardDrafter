import os
from urllib.parse import quote

from celery import Celery


def _build_redis_url() -> str:
    host = os.getenv("REDIS_HOST", "localhost")
    port = os.getenv("REDIS_PORT", "6379")
    password = os.getenv("REDIS_PASSWORD", "")
    if password:
        return f"redis://:{quote(password, safe='')}@{host}:{port}/0"
    return f"redis://{host}:{port}/0"


REDIS_URL = _build_redis_url()

celery_app = Celery(
    "cardsim_analytics",
    broker=REDIS_URL,
    backend=REDIS_URL,
    include=["app.tasks.leaderboard"],
)

# Production-hardened Celery configuration:
# - task_acks_late + task_reject_on_worker_lost: solves the BLPOP crash-drop gap by keeping
#   unacknowledged tasks in Redis until completion and re-queueing if a worker dies mid-task.
# - worker_prefetch_multiplier=1: prevents one worker from hoarding long-running batch tasks.
# - visibility_timeout=300: automatically redelivers stalled tasks after 5 minutes.
celery_app.conf.update(
    task_serializer="json",
    accept_content=["json"],
    result_serializer="json",
    timezone="UTC",
    enable_utc=True,
    task_acks_late=True,
    task_reject_on_worker_lost=True,
    worker_prefetch_multiplier=1,
    broker_transport_options={"visibility_timeout": 300},
    result_expires=3600,
    beat_schedule={
        "recompute-luck-leaderboard-every-5m": {
            "task": "app.tasks.leaderboard.recompute_luck_leaderboard",
            "schedule": 300.0,
        },
    },
)
