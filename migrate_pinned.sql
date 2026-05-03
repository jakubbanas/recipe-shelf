-- Migration: Add pinned column and index to recipes table
ALTER TABLE recipes ADD COLUMN pinned INTEGER NOT NULL DEFAULT 0;
CREATE INDEX IF NOT EXISTS idx_recipes_pinned ON recipes (pinned DESC);
