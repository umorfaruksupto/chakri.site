-- Reverse of migrations/0246_ads_and_traffic.sql. NOT in migrations/ (see 0135's down file).
-- Destroys all ads and all recorded ad/traffic events. Take a dump first if they matter.
DROP TABLE IF EXISTS ad_events_daily;
DROP TABLE IF EXISTS traffic_events_daily;
DROP TABLE IF EXISTS ads;
