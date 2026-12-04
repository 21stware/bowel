# Skins

Each folder here is a skin pack for Bowel: a `skin.json` and the images it names. They are published to the gallery at [bowel.dev/skins](https://bowel.dev/skins/), and the app downloads them from there (Settings → 皮肤 → 皮肤库 / Skin gallery). A pack is data only and never runs code; the app checks its signature and every file's hash before using it.

## Make one

1. Fork the repository and start a pack: `bowel skin new my-skin --from paper`.
2. Edit `skins/my-skin/skin.json`. [`AGENTS.md`](AGENTS.md) walks through it with examples (a palette, textures, scatters, symbols, a seasonal skin) and the common mistakes; [`docs/skin-format.md`](../docs/skin-format.md) is the full format, and [`schema.json`](schema.json) describes every field.
3. Check and look: `bowel skin check skins/my-skin`, then `bowel skin render skins/my-skin --appearance dark -o dark.png`. In the app, Settings → 皮肤 → 从文件夹载入 (Load from folder) redraws it on every save.
4. Open a pull request. CI checks the pack and posts light and dark previews on it. Once merged, the skin is in the gallery.

Raise `version` whenever you change a published pack, so installed copies update.

Writing skins with an agent works well: point it at `AGENTS.md` and let it run the check and render loop.

## Here now

- [`paper`](paper/skin.json): the default, and the smallest real pack.
- [`christmas`](christmas/skin.json): the reference that uses nearly every feature.
