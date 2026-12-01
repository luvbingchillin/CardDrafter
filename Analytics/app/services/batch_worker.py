"""First-principles distributed worker reference (Redis LIST + SET NX EX lease + heartbeat).

Retained as a conceptual reference for distributed lease mechanics. Production periodic and
on-demand batch tasks run through Celery (app/celery_app.py and app/tasks/leaderboard.py).
"""

import json
import logging
import os
import socket
import threading
import uuid

import redis

from app.services.stream_consumer import get_mongo_db, init_redis

logger = logging.getLogger(__name__)

TASK_QUEUE = "queue:batch_tasks"

  
DLQ_QUEUE = "queue:batch_dlq"

  
LEASE_TTL_SECONDS = 60

  
HEARTBEAT_INTERVAL_SECONDS = 15

  
MAX_RETRIES = 3

  
WORKER_ID = f"{socket.gethostname()}-{os.getpid()}-{uuid.uuid4().hex[:6]}"

def _heartbeat_loop(r: redis.Redis, lock_key:str, stop_event:threading.Event)->None:
    while not stop_event.wait(HEARTBEAT_INTERVAL_SECONDS):
        if r.get(lock_key) != WORKER_ID:
            break
        r.pexpire(lock_key, LEASE_TTL_SECONDS*1000)

def execute_task(job: dict)->None:
    task_type = job.get("task_type")
    if task_type == "RECOMPUTE_LUCK_LEADERBOARD":
        get_mongo_db()
        logger.info("LB")
    else:
        raise ValueError(f"Unsupported task_type: {task_type}")


def process_job(r:redis.Redis, raw_payload:str)->None:
    try:
        job = json.loads(raw_payload)
    except json.JSONDecodeError:
        r.rpush(DLQ_QUEUE, raw_payload)
        return
    if not isinstance(job, dict):
        r.rpush(DLQ_QUEUE, raw_payload)
        return
    job_id = job.get("job_id")
    if not job_id:
        r.rpush(DLQ_QUEUE, raw_payload)
        return
    lock_key = f"lock:job:{job_id}"
    acquired = r.set(lock_key, WORKER_ID, nx=True, ex=LEASE_TTL_SECONDS)
    if not acquired:
        return
    heartbeat_stop = threading.Event()
    hb_thread = threading.Thread(target=_heartbeat_loop, args=(r, lock_key, heartbeat_stop), daemon=True)
    hb_thread.start()
    try:
        execute_task(job)
    except Exception as e:
        logger.exception(f"Job {job_id} failed: {e}")
        retries = job.get("retries", 0) + 1
        job["retries"] = retries
        if retries <= MAX_RETRIES:
            r.rpush(TASK_QUEUE, json.dumps(job))
        else:
            r.rpush(DLQ_QUEUE, json.dumps(job))
    finally:
        heartbeat_stop.set()
        hb_thread.join(timeout=2)
        if r.get(lock_key) == WORKER_ID:
            r.delete(lock_key)


def run_batch_worker(stop_event: threading.Event) -> None:
    r = init_redis()
    while not stop_event.is_set():
        try:
            item = r.blpop(TASK_QUEUE, timeout=2)
            if not item:
                continue
            _, raw_payload = item
            process_job(r, raw_payload)
        except Exception as e:
            logger.exception(f"Batch worker loop error: {e}")
            stop_event.wait(1)


if __name__ == "__main__":
    logging.basicConfig(level=logging.INFO)
    stop = threading.Event()
    try:
        run_batch_worker(stop)
    except KeyboardInterrupt:
        stop.set()