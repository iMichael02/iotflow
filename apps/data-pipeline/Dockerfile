# Build context: the repository root. A one-off job: aggregates one UTC day of Silver into Gold, then exits.
FROM ghcr.io/astral-sh/uv:python3.13-bookworm-slim AS build
ENV UV_COMPILE_BYTECODE=1 UV_LINK_MODE=copy UV_PYTHON_DOWNLOADS=0
WORKDIR /app
COPY apps/data-pipeline/pyproject.toml apps/data-pipeline/uv.lock ./
RUN uv sync --frozen --no-dev --no-install-project
COPY apps/data-pipeline/src src
RUN uv sync --frozen --no-dev --no-editable

# Same Python location as the build image, so the copied virtual environment works as is.
FROM python:3.13-slim-bookworm
RUN useradd --system --uid 10001 --no-create-home app
COPY --from=build /app/.venv /app/.venv
ENV PATH="/app/.venv/bin:$PATH"
USER app
# Without an argument it aggregates yesterday (UTC); pass YYYY-MM-DD to choose a day.
ENTRYPOINT ["python", "-m", "data_pipeline"]
