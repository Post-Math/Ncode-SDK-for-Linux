package pdf

import (
	"fmt"

	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/model"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/types"

	"github.com/Post-Math/Ncode-SDK-for-Linux/pattern"
)

// pageArtifact bundles the per-page outputs of processPage. The artwork
// is flushed to disk (multi-MB CMYK) and the mask rides in memory
// (~4–5 MB packed 1-bit per A4 page at 600 DPI — cheaper than a
// round-trip through PNG).
type pageArtifact struct {
	artworkTIFF string
	mask        pattern.Bitmap
	orient      Orientation
}

// buildImageMaskXObject packs bm into a 1-bpp ImageMask stream and
// adds it to ctx as a new indirect object. The returned IndirectRef is
// the handle attached to each page's /Resources/XObject map.
//
// The bitmap convention is "0 = dot, 1 = background". With the
// /Decode [0 1] entry below, PDF paints the current fill colour where
// the stored bit is 0 — i.e., on dot pixels — and leaves the rest
// transparent. bm.Data is already stride-aligned to (width+7)/8 bytes,
// MSB-first, which is exactly the row layout PDF expects for 1-bpp.
func buildImageMaskXObject(ctx *model.Context, bm pattern.Bitmap) (*types.IndirectRef, error) {
	sd, err := ctx.XRefTable.NewStreamDictForBuf(bm.Data)
	if err != nil {
		return nil, fmt.Errorf("new stream: %w", err)
	}
	sd.InsertName("Type", "XObject")
	sd.InsertName("Subtype", "Image")
	sd.InsertInt("Width", bm.Width)
	sd.InsertInt("Height", bm.Height)
	sd.InsertInt("BitsPerComponent", 1)
	sd.InsertBool("ImageMask", true)
	sd.Insert("Decode", types.Array{types.Float(0), types.Float(1)})
	if err := sd.Encode(); err != nil {
		return nil, fmt.Errorf("encode mask: %w", err)
	}
	return ctx.XRefTable.IndRefForNewObject(*sd)
}

// appendContentStream adds a new content stream to pageDict that draws
// maskRef as a 1×1-scaled ImageMask filling the page. The caller must
// have already inserted maskRef into Resources/XObject under maskName.
//
// PDF's /Contents can be either a single indirect reference to one
// stream or an array of indirect references to several streams that
// the reader concatenates in order. We always produce the array form
// because ImportImagesFile leaves a single-ref /Contents behind and
// we need to extend it without rewriting the existing artwork stream.
func appendContentStream(ctx *model.Context, pageDict types.Dict, maskName string, pageWpt, pageHpt float64) error {
	instr := fmt.Sprintf("q\n0 0 0 1 k\n%.4f 0 0 %.4f 0 0 cm\n/%s Do\nQ\n",
		pageWpt, pageHpt, maskName)
	sd, err := ctx.XRefTable.NewStreamDictForBuf([]byte(instr))
	if err != nil {
		return fmt.Errorf("new content stream: %w", err)
	}
	if err := sd.Encode(); err != nil {
		return fmt.Errorf("encode content: %w", err)
	}
	csRef, err := ctx.XRefTable.IndRefForNewObject(*sd)
	if err != nil {
		return fmt.Errorf("create content stream: %w", err)
	}

	existing, ok := pageDict.Find("Contents")
	if !ok {
		pageDict.Insert("Contents", types.Array{*csRef})
		return nil
	}
	switch v := existing.(type) {
	case types.Array:
		pageDict.Update("Contents", append(v, *csRef))
	case types.IndirectRef:
		pageDict.Update("Contents", types.Array{v, *csRef})
	default:
		return fmt.Errorf("unexpected /Contents type %T", existing)
	}
	return nil
}

// addMaskToResources registers maskRef under maskName in the page's
// Resources/XObject dict. If the dict already has an entry with that
// name, returns an error rather than silently overwriting.
func addMaskToResources(ctx *model.Context, pageDict types.Dict, maskRef *types.IndirectRef, maskName string) error {
	resRaw, ok := pageDict.Find("Resources")
	if !ok {
		return fmt.Errorf("page dict missing /Resources")
	}
	resDict, err := ctx.XRefTable.DereferenceDict(resRaw)
	if err != nil {
		return fmt.Errorf("deref resources: %w", err)
	}
	xoRaw, ok := resDict.Find("XObject")
	if !ok {
		xoDict := types.NewDict()
		xoDict.Insert(maskName, *maskRef)
		resDict.Insert("XObject", xoDict)
		return nil
	}
	xoDict, err := ctx.XRefTable.DereferenceDict(xoRaw)
	if err != nil {
		return fmt.Errorf("deref xobject: %w", err)
	}
	if _, exists := xoDict.Find(maskName); exists {
		return fmt.Errorf("page already has /%s xobject — refusing to overwrite", maskName)
	}
	xoDict.Insert(maskName, *maskRef)
	return nil
}
