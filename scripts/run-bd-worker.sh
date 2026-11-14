#!/bin/sh
# The Go workers remain run-once commands. This container owns their schedule.
set -u
case "${WORKER_ROLE:-}" in
  employer) interval=86400; providers='company_career_page_crawler brac trakstar pinpoint' ;;
  government) interval=21600; providers='teletalk_portal bd_gov_portal' ;;
  ai) interval=3600; providers='' ;;
  *) echo 'WORKER_ROLE must be employer, government, or ai' >&2; exit 2 ;;
esac
child=''
stop() {
  if [ -n "$child" ]; then kill -TERM "$child" 2>/dev/null || true; wait "$child" || true; fi
  exit 0
}
trap stop TERM INT
run() {
  "$@" &
  child=$!
  wait "$child"
  result=$?
  child=''
  return "$result"
}
while :; do
  started=$(date +%s)
  failed=0
  if [ "$WORKER_ROLE" = ai ]; then
    run /app/enrich || failed=1
  else
    if [ "$WORKER_ROLE" = employer ]; then
      run /app/discover-bd-boards --apply || failed=1
    fi
    for provider in $providers; do
      run /app/ingest "$provider" --ignore-quiet || failed=1
    done
    run /app/recount-companies || failed=1
    run /app/crawl-health || failed=1
  fi
  # Crawling needs only PostgreSQL. Drain search only when an index is configured.
  if [ -z "${MEILI_MASTER_KEY:-}" ]; then
    echo "$WORKER_ROLE: Meilisearch is not configured; skipping search drain"
  elif [ "$WORKER_ROLE" = employer ]; then
    run /app/search-drain --sync-keywords || failed=1
  else
    run /app/search-drain || failed=1
  fi
  if [ "$failed" -eq 0 ]; then
    date -u > /tmp/worker-healthy
  else
    rm -f /tmp/worker-healthy
    echo "$WORKER_ROLE: run failed; retrying on the next scheduled pass" >&2
  fi
  remaining=$((interval - $(date +%s) + started))
  if [ "$remaining" -gt 0 ]; then run sleep "$remaining" || true; fi
done
