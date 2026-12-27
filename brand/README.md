# 撮訳 · Satsuyaku

The Enso and focus dot are drawn geometrically. The wordmarks use outlines from
Noto Serif CJK JP SemiBold and Noto Sans CJK JP Medium, both licensed under
[SIL OFL 1.1](https://openfontlicense.org/open-font-license-official-text/).
The project uses [Apache-2.0](../LICENSE). No font files are bundled.

To rebuild, install Python packages `fonttools`, `Pillow` and `resvg-py`.
Set `NOTO_FONT_DIR` to the directory containing `NotoSerifCJKjp-SemiBold.otf`
and `NotoSansCJKjp-Medium.otf`, or put them in `prototype/brand/src/fonts/`.
Run `python prototype/brand/src/build_brand.py` then
`python prototype/brand/src/raster.py` to sync the prototype, this directory,
the console and Android icons.
