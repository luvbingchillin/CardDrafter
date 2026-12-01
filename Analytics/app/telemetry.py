import logging
import os

from fastapi import FastAPI, Response
from opentelemetry import trace
from opentelemetry.exporter.otlp.proto.http.trace_exporter import OTLPSpanExporter
from opentelemetry.instrumentation.fastapi import FastAPIInstrumentor
from opentelemetry.instrumentation.grpc import GrpcInstrumentorServer
from opentelemetry.sdk.resources import Resource
from opentelemetry.sdk.trace import TracerProvider
from opentelemetry.sdk.trace.export import BatchSpanProcessor
from prometheus_client import CONTENT_TYPE_LATEST, Counter, generate_latest

logger = logging.getLogger(__name__)

# Domain Prometheus counter exposed at /metrics
PACK_EVENTS_PROCESSED = Counter(
    "cardsim_analytics_pack_events_processed_total",
    "Total pack opening stream events persisted by the Python analytics consumer.",
)

# TODO(learning-track-A): Add a Gauge for Redis Stream pending count (XPENDING lag)
# or a Histogram tracking batch processing latency in stream_consumer.py.

_grpc_instrumented = False


def setup_telemetry(app: FastAPI, service_name: str = "cardsim-analytics") -> None:
    """
    Configures OpenTelemetry distributed tracing (FastAPI + gRPC server) and mounts
    a Prometheus /metrics scrape endpoint on the FastAPI app.
    """
    global _grpc_instrumented

    resource = Resource.create({"service.name": service_name})
    provider = TracerProvider(resource=resource)

    otlp_endpoint = os.getenv("OTEL_EXPORTER_OTLP_ENDPOINT")
    if otlp_endpoint:
        # OTLP HTTP exporter reads OTEL_EXPORTER_OTLP_ENDPOINT (e.g. http://jaeger:4318)
        exporter = OTLPSpanExporter()
        provider.add_span_processor(BatchSpanProcessor(exporter))
        logger.info("OpenTelemetry OTLP trace export enabled for %s -> %s", service_name, otlp_endpoint)
    else:
        logger.info("OTEL_EXPORTER_OTLP_ENDPOINT not set; tracing active locally without remote export")

    trace.set_tracer_provider(provider)

    FastAPIInstrumentor.instrument_app(app, excluded_urls="/metrics,/health")

    if not _grpc_instrumented:
        GrpcInstrumentorServer().instrument()
        _grpc_instrumented = True

    @app.get("/metrics", include_in_schema=False)
    def metrics():
        return Response(content=generate_latest(), media_type=CONTENT_TYPE_LATEST)
