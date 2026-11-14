-- Reservations survive worker restarts and concurrent workers. Failed attempts
-- still consume the day's budget because a model call may already be billed.
CREATE TABLE IF NOT EXISTS enrichment_daily_budget (
    day date PRIMARY KEY,
    -- squawk-ignore prefer-bigint-over-int -- configured daily limit is at most 100000
    reserved integer NOT NULL DEFAULT 0 CHECK (reserved >= 0)
);
