"""Real photos for the demo catalog, from Wikimedia Commons (free licenses only).

Reads photos.json (which Commons file goes to which demo product) and writes into an
output folder (default /tmp/planeta-photos):
  images/photo-NN.jpg   800×1000 (the 4:5 card), turned upright, WITHOUT EXIF metadata
  photos.sql            UPDATE clothes … in ONE transaction (only products that still show
                        the demo drawing seed-NN.svg: a photo uploaded in the admin stays)
  photos_undo.sql       puts the drawings and the old colours back
and regenerates templates/static/photo-credits.html: who took each photo and its license.
Credits are not optional: CC BY / CC BY-SA allow use in a shop ONLY with attribution.

Nothing touches the database here: apply_photos.sh does that (after you agree).
usage: python scripts/seed/fetch_photos.py [out-dir]
"""
import html
import io
import json
import os
import re
import sys
import time
import urllib.error
import urllib.parse
import urllib.request

from PIL import Image, ImageOps

HERE = os.path.dirname(os.path.abspath(__file__))
REPO = os.path.dirname(os.path.dirname(HERE))
OUT = sys.argv[1] if len(sys.argv) > 1 else "/tmp/planeta-photos"
API = "https://commons.wikimedia.org/w/api.php?"
# Wikimedia asks every script to say what it is; it slows down anonymous floods (HTTP 429).
UA = {"User-Agent": "planeta-qosshy-demo-seed/1.0 (educational demo shop; one-off seed script)"}
SIZE = (800, 1000)  # the catalog card is 4:5 (style.css: aspect-ratio 4 / 5)


def get(url):
    """A pause before every request, and a longer wait when Wikimedia answers 429."""
    for wait in (1, 5, 15, 40):
        time.sleep(wait)
        try:
            with urllib.request.urlopen(urllib.request.Request(url, headers=UA), timeout=60) as r:
                return r.read()
        except urllib.error.HTTPError as e:
            if e.code != 429:
                raise
    raise RuntimeError("Wikimedia keeps answering 429 for " + url)


def text(v):
    """Commons metadata is HTML ('<a href=…>Author</a>'); credits need plain text."""
    return html.unescape(re.sub(r"<[^>]+>", "", v or "")).strip()


def author(v):
    """The author's name: some files put a whole note into the field ("I would appreciate
    being notified…" on the next lines). The name is the first line; spaces squeezed."""
    lines = [l for l in text(v).splitlines() if l.strip()]
    return " ".join(lines[0].split()) if lines else ""


def file_info(titles):
    """Author, license, page and a 1000 px wide copy for up to 50 files in ONE request."""
    q = {"action": "query", "format": "json", "titles": "|".join(titles), "prop": "imageinfo",
         "iiprop": "url|extmetadata", "iiurlwidth": 1000}
    data = json.loads(get(API + urllib.parse.urlencode(q)))["query"]
    renamed = {n["from"]: n["to"] for n in data.get("normalized", [])}
    by_title = {p["title"]: p for p in data["pages"].values()}
    info = {}
    for t in titles:
        p = by_title.get(renamed.get(t, t))
        if not p or "imageinfo" not in p:
            raise SystemExit(f"Commons has no file {t!r} (renamed or deleted?)")
        ii, md = p["imageinfo"][0], p["imageinfo"][0].get("extmetadata", {})
        info[t] = {"thumb": ii["thumburl"], "page": ii["descriptionurl"],
                   "author": author(md.get("Artist", {}).get("value")) or "неизвестен",
                   "license": text(md.get("LicenseShortName", {}).get("value")),
                   "license_url": text(md.get("LicenseUrl", {}).get("value"))}
    return info


def card(data, focus_x=0.5, focus_y=0.5, fit=False):
    """Upright, cropped to 4:5 around the focus point (0..1), resized to 800×1000.
    fit=True: the WHOLE photo instead (a wide shot of a cap would lose half the cap to the
    crop), on a background of the photo's own corner colour, so the edge doesn't show."""
    im = ImageOps.exif_transpose(Image.open(io.BytesIO(data))).convert("RGB")  # phones store "rotate me" in EXIF
    if fit:
        im.thumbnail(SIZE, Image.LANCZOS)
        x, y = (SIZE[0] - im.width) // 2, (SIZE[1] - im.height) // 2
        canvas = Image.new("RGB", SIZE)
        # Each empty band gets the average colour of the photo edge it touches (a grey wall
        # above, a white table below), so the photo blends in instead of sitting in a box.
        if y:  # bands above and below
            canvas.paste(edge_colour(im.crop((0, 0, im.width, 1))), (0, 0, SIZE[0], y + 1))
            canvas.paste(edge_colour(im.crop((0, im.height - 1, im.width, im.height))), (0, y + im.height - 1, SIZE[0], SIZE[1]))
        if x:  # bands left and right
            canvas.paste(edge_colour(im.crop((0, 0, 1, im.height))), (0, 0, x + 1, SIZE[1]))
            canvas.paste(edge_colour(im.crop((im.width - 1, 0, im.width, im.height))), (x + im.width - 1, 0, SIZE[0], SIZE[1]))
        canvas.paste(im, (x, y))
        return canvas
    w, h = im.size
    if w / h > SIZE[0] / SIZE[1]:  # too wide: cut the sides
        cw = round(h * SIZE[0] / SIZE[1])
        x = min(max(round(focus_x * w - cw / 2), 0), w - cw)
        im = im.crop((x, 0, x + cw, h))
    else:  # too tall: cut top/bottom
        ch = round(w * SIZE[1] / SIZE[0])
        y = min(max(round(focus_y * h - ch / 2), 0), h - ch)
        im = im.crop((0, y, w, y + ch))
    return im.resize(SIZE, Image.LANCZOS)


def edge_colour(strip):
    """The average colour of a 1-pixel strip of the photo."""
    return strip.resize((1, 1), Image.BOX).getpixel((0, 0))


def sql(s):
    return "'" + s.replace("'", "''") + "'"


def main():
    items = json.load(io.open(os.path.join(HERE, "photos.json"), encoding="utf-8"))
    os.makedirs(os.path.join(OUT, "images"), exist_ok=True)
    info = file_info([it["file"] for it in items])

    up = ["BEGIN;"]
    undo = ["BEGIN;"]
    rows = []
    for it in items:
        n, meta = it["n"], info[it["file"]]
        name = f"photo-{n:02d}.jpg"
        im = card(get(meta["thumb"]), it.get("focus_x", 0.5), it.get("focus_y", 0.5), it.get("fit", False))
        # No exif= argument: the copy is saved WITHOUT the original metadata (camera,
        # date, sometimes the GPS position of the photographer's home).
        im.save(os.path.join(OUT, "images", name), quality=84, optimize=True, progressive=True)
        up.append(f"UPDATE clothes SET image_url = '/uploads/clothes/{name}', color = {sql(it['color'])}"
                  f" WHERE title = {sql(it['title'])} AND image_url = '/uploads/clothes/seed-{n:02d}.svg';")
        undo.append(f"UPDATE clothes SET image_url = '/uploads/clothes/seed-{n:02d}.svg', color = {sql(it['seed_color'])}"
                    f" WHERE title = {sql(it['title'])} AND image_url = '/uploads/clothes/{name}';")
        rows.append((it, meta, name))
        print(f"{n:2d} {name}  {meta['license']:14s} {it['title']}")
    up.append("COMMIT;")
    undo.append("COMMIT;")
    io.open(os.path.join(OUT, "photos.sql"), "w", encoding="utf-8").write("\n".join(up) + "\n")
    io.open(os.path.join(OUT, "photos_undo.sql"), "w", encoding="utf-8").write("\n".join(undo) + "\n")
    write_credits(rows)
    print(f"done: {len(rows)} photos in {OUT}")


def link(url, label):
    """<a href="url">label</a>, escaped; just the label when there is no URL (public domain)."""
    if not url:
        return html.escape(label)
    return f'<a href="{html.escape(url)}">{html.escape(label)}</a>'


def write_credits(rows):
    trs = "\n".join(
        f"      <tr><td>{html.escape(it['title'])}</td>"
        f"<td>{link(m['page'], it['file'].removeprefix('File:'))}</td>"
        f"<td>{html.escape(m['author'])}</td>"
        f"<td>{link(m['license_url'], m['license'])}</td></tr>"
        for it, m, _ in rows)
    page = f"""<!DOCTYPE html>
<html lang="ru">
<head>
  <meta charset="UTF-8">
  <meta name="viewport" content="width=device-width, initial-scale=1.0">
  <title>Фото товаров: авторы и лицензии — Planeta Qosshy</title>
  <link rel="stylesheet" href="/static/css/style.css">
  <link rel="icon" href="/static/image/earth.png" type="image/png">
  <!-- Generated by scripts/seed/fetch_photos.py from photos.json. Do not edit by hand. -->
</head>
<body>
<div class="page-content credits-page">
  <p><a href="/">← На главную</a></p>
  <h1 class="page-title">Фото товаров: авторы и лицензии</h1>
  <p>Это демонстрационный магазин. Фотографии товаров взяты с
    <a href="https://commons.wikimedia.org/">Wikimedia Commons</a> под свободными лицензиями.
    Каждая приведена к формату 4:5 (обрезана или вписана с полями) и уменьшена; изменённые копии распространяются на тех же
    условиях, что и оригинал (для CC BY-SA — тоже под CC BY-SA). Настоящий магазин снимает свои товары сам.</p>
  <div class="credits-scroll">
  <table class="data-table">
    <thead><tr><th>Товар</th><th>Фото (источник)</th><th>Автор</th><th>Лицензия</th></tr></thead>
    <tbody>
{trs}
    </tbody>
  </table>
  </div>
</div>
</body>
</html>
"""
    io.open(os.path.join(REPO, "templates", "static", "photo-credits.html"), "w", encoding="utf-8").write(page)


if __name__ == "__main__":
    main()
