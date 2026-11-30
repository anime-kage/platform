#!/usr/bin/env python3
"""Fill a backup source for every OP/ED song in game_themes, from AnisongDB.

The arcade plays songs from AnimeThemes. When their media servers went down on
26 Sep 2026 every theme round loaded with a silent player, so each song now
also carries the same song from AnisongDB (the Anime Music Quiz song database),
whose files live on AMQ's own servers. The page switches over by itself.

    DATABASE_URL=... python3 import-theme-backups.py            # fill what is missing
    DATABASE_URL=... python3 import-theme-backups.py --dry-run  # report only

Run it after import-themes.py so new songs get a backup too. Songs are matched on
the series' MAL id plus OP/ED and its number (OP1, ED2...). When a number has
more than one entry, the one whose title matches ours wins; otherwise the
original broadcast version. It is still the right series either way, which is
what players guess.
"""
import json, os, re, sys, time, urllib.request

import psycopg2

API = "https://anisongdb.com/api/mal_ids_request"
# AMQ serves the same files from several regions; the European one is closest to
# our players. Override with MEDIA_HOST if it ever goes away.
HOST = os.getenv("MEDIA_HOST", "https://eudist.animemusicquiz.com").rstrip("/")
BUFFER = float(os.getenv("THEMES_BUFFER", "3"))
# Their Cloudflare answers 403 to Python's default user agent.
UA = "Anime-Kage/1.0 (theme backup import; +https://anime-kage.ro)"
BATCH = 500  # the API's own maximum per request


def norm(s: str) -> str:
    return re.sub(r"[^a-z0-9]", "", (s or "").lower())


def fetch(mal_ids):
    body = json.dumps({"mal_ids": mal_ids}).encode()
    req = urllib.request.Request(API, data=body, headers={"Content-Type": "application/json", "User-Agent": UA})
    with urllib.request.urlopen(req, timeout=120) as r:
        return json.load(r)


def main() -> int:
    dsn = os.getenv("DATABASE_URL")
    if not dsn:
        print("DATABASE_URL is required", file=sys.stderr)
        return 2
    dry = "--dry-run" in sys.argv
    conn = psycopg2.connect(dsn)
    cur = conn.cursor()
    cur.execute("""SELECT t.id, a.mal_id, t.slug, coalesce(t.song_title, '')
                     FROM game_themes t JOIN anime a ON a.id = t.anime_id
                    WHERE t.alt_audio_url IS NULL AND a.mal_id IS NOT NULL""")
    todo = cur.fetchall()
    mals = sorted({m for _, m, _, _ in todo})
    print(f"{len(todo)} songs without a backup, across {len(mals)} series")

    songs = {}
    for i in range(0, len(mals), BATCH):
        for s in fetch(mals[i:i + BATCH]):
            mal = (s.get("linked_ids") or {}).get("myanimelist")
            m = re.match(r"(Opening|Ending) (\d+)", s.get("songType") or "")
            if not (mal and m and s.get("audio")):
                continue
            key = (int(mal), "OP" if m.group(1) == "Opening" else "ED", int(m.group(2)))
            songs.setdefault(key, []).append(s)
        time.sleep(BUFFER)

    filled = exact = 0
    for tid, mal, slug, title in todo:
        m = re.match(r"(OP|ED)(\d+)", slug.upper())
        cands = songs.get((mal, m.group(1), int(m.group(2)))) if m else None
        if not cands:
            continue
        same = [c for c in cands if norm(c.get("songName")) == norm(title)]
        plain = [c for c in cands if not c.get("isDub") and not c.get("isRebroadcast")]
        pick = (same or plain or cands)[0]
        exact += bool(same)
        video = pick.get("HQ") or pick.get("MQ")
        if not dry:
            cur.execute("UPDATE game_themes SET alt_audio_url = %s, alt_video_url = %s WHERE id = %s",
                        (f"{HOST}/{pick['audio']}", f"{HOST}/{video}" if video else None, tid))
        filled += 1
    if not dry:
        conn.commit()
    print(f"{'would fill' if dry else 'filled'} {filled}/{len(todo)} ({exact} with the same song title)")
    return 0


if __name__ == "__main__":
    sys.exit(main())
