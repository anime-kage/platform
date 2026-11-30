# Data

`anime-links.csv` lists every active episode source in the catalogue: one row
per series, episode and link, exported from `content_links` (duplicate VTBE
rows, stored once per playback kind, appear once).

Columns: `series`, `slug`, `mal_id`, `episode`, `provider`, `url`.

The file is published as a Release download rather than kept in the
repository, so the git history stays small:
https://github.com/anime-kage/platform/releases/download/v2026.11/anime-links.csv
