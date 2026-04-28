# PDF pipeline

`pdf.Publish` produces a two-layer PDF whose structure mirrors NeoLAB's
own Ncoded reference PDFs:

1. A **DeviceCMYK artwork image** carries the source page content with
   K forced to 0 everywhere (`(C, M, Y, 0) = (255-R, 255-G, 255-B, 0)`).
2. A **1-bpp PDF ImageMask** drawn in pure K (`0 0 0 1 k`) carries the
   Ncode dots on top.

Pure K from the mask is the only K ink on the page. This is what
guarantees pen-readable dots regardless of the printer's colour
management — no profile in the chain can reduce K below the threshold
the pen detects, and no profile can introduce K elsewhere on the page.

## Per-page steps

For each source page, in order:

1. **Render to RGB raster** — go-fitz (MuPDF) renders at the target DPI
   (600 default).
2. **Letterbox to A4** — the page is centred on a white A4 canvas at
   the same DPI. Orientation is auto-selected to minimise letterbox
   area.
3. **Generate Ncode bitmap** — the Generator (typically
   `pattern/neolab`) produces a 1-bpp dot raster sized to the A4 canvas.
4. **(Optional) Cluster merge** — if the SDK ran with `isBold=true` and
   you want a 1-px-per-dot footprint, `ClusterMerge=true` collapses each
   2×2 cluster to its top-left pixel.
5. **(Optional) Dilation** — apply a kernel from `pattern/kernels`
   (Tri3, Tri4, Diamond4, custom). The dilation runs on the bitmap
   before the ImageMask is built.
6. **K-removal CMYK conversion** — `CompositeCMYKArtwork` produces a
   K-free CMYK image of the artwork. The dot bitmap is **not** baked in
   here; it stays a separate ImageMask.
7. **Save artwork as LZW-predictor TIFF** — pdfcpu's
   `ImportImagesFile` ingests this directly. Lossless matters for
   1-pixel dots.

After all pages are processed:

1. pdfcpu builds one PDF page per artwork TIFF and merges them.
2. The resulting PDF is reopened; for each page, the per-page Ncode
   bitmap is added as a 1-bpp ImageMask XObject (`/NcMask`) and a fresh
   content stream is appended that paints `q 0 0 0 1 k W H 0 0 cm
   /NcMask Do Q`.

## Why TIFF for the artwork

The artwork raster is multi-MB at 600 DPI on A4. We need a lossless
codec pdfcpu accepts; PNG decodes back to RGB (we'd lose the K-removal
pre-conversion), and pdfcpu's flate-encoded JPEG path is lossy. TIFF
with LZW + predictor is bit-exact and the `hhrutter/tiff` library is
already a transitive dependency of pdfcpu.

## Known limitations

- The pipeline assumes A4 output. Letter / B5 / etc. would need a
  matching change in `pdf/a4.go` and the Ncode `width-inch / height-inch`
  passed to the Generator.
- Multi-column or rotated layouts are not auto-detected — every source
  page is letterboxed as a single image.
- The output is a flat raster artwork plus a vector dot mask. Searchable
  text / form fields from the source PDF do not survive this pipeline.
- ICC OutputIntent embedding (PDF/X) is not included in this SDK release.
  If your downstream printer requires it, attach it after `Publish`
  returns using your preferred PDF library.

## Reference

The composition rule is taken verbatim from the `cpp/sampleApp(mupdf)`
sample in [NeoSmartpen/Ncode-SDK2.0](https://github.com/NeoSmartpen/Ncode-SDK2.0)
(`main.cpp:148-176`). The two-layer ImageMask structure matches the
Ncoded reference PDFs NeoLAB ships under `cs/sampleApp(Ncode_cs_adobe)`.
