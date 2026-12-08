-- CURU-036 makes coaching Markdown the sole activity progression source.
-- The application has no retained user dataset in this milestone, so the
-- obsolete normalized rows are removed in a forward migration rather than
-- preserved as a second authoring model.
DROP TABLE IF EXISTS curu.session_placement_progressions;
DROP TABLE IF EXISTS curu.activity_progressions;
