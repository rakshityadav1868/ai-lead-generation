-- 018_unipile_discovery_cursor.sql - rotation cursor for Unipile people search.
--
-- LinkedIn returns the same first page for the same query day after day, so a
-- campaign that always starts its source queue at index 0 re-reads yesterday's
-- results and discovers nobody new. The engine slides a window over the title
-- and keyword lists each run; this column is where that position survives
-- between runs. Mirrors Omentir's peopleEngineCursor.

alter table campaigns
  add column if not exists unipile_source_cursor int not null default 0;
