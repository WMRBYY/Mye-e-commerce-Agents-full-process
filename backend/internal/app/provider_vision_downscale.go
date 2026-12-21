package app

import (
	"bytes"
	"encoding/base64"
	"image"
	"image/jpeg"
	_ "image/png"

	_ "golang.org/x/image/webp"
)

// ecommerceDirectionsVisionEdge is the long edge sent to the vision model when
// recommending directions. Identifying the product and its colors does not
// need full resolution, and a 1–2 MB original adds about ten seconds of upload
// and image-token processing per request.
const (
	ecommerceDirectionsVisionEdge = 1024
	inlineVisionPassthroughBytes  = 400 << 10
)

// downscaleVisionImage returns a compact copy no larger than maxEdge on the
// long edge. It keeps the original when it is already small, cannot be decoded,
// or the re-encoded copy would not be smaller.
func downscaleVisionImage(data []byte, maxEdge int) ([]byte, string, bool) {
	smaller, mimeType, _, _, ok := downscaleVisionImageWithDims(data, maxEdge)
	return smaller, mimeType, ok
}

func downscaleVisionImageWithDims(data []byte, maxEdge int) ([]byte, string, int, int, bool) {
	if maxEdge <= 0 {
		return nil, "", 0, 0, false
	}
	config, format, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || (format != "jpeg" && format != "png" && format != "webp") {
		return nil, "", 0, 0, false
	}
	if config.Width <= maxEdge && config.Height <= maxEdge && len(data) <= inlineVisionPassthroughBytes {
		return nil, "", 0, 0, false
	}
	decoded, _, err := decodeImageWithEXIF(data)
	if err != nil {
		return nil, "", 0, 0, false
	}
	frame, targetWidth, targetHeight := scaleTextModelImage(decoded, maxEdge)
	if targetWidth <= 0 || targetHeight <= 0 {
		return nil, "", 0, 0, false
	}
	if !imageIsOpaque(frame) {
		if encoded := encodeTextModelPNG(frame); encoded != nil && len(encoded) <= inlineVisionPassthroughBytes && len(encoded) < len(data) {
			return encoded, "image/png", targetWidth, targetHeight, true
		}
		// Transparent PNG areas become white when JPEG-encoded so dark outlines remain readable.
		frame = flattenTextModelImage(frame)
	}
	var out bytes.Buffer
	if err := jpeg.Encode(&out, frame, &jpeg.Options{Quality: 85}); err == nil && out.Len() < len(data) {
		return out.Bytes(), "image/jpeg", targetWidth, targetHeight, true
	}
	if max(config.Width, config.Height) > maxEdge {
		if encoded := encodeTextModelPNG(frame); encoded != nil && len(encoded) < len(data) {
			return encoded, "image/png", targetWidth, targetHeight, true
		}
	}
	return nil, "", 0, 0, false
}

func ecommerceDirectionsVisionTask(input *canvasGenerationInput) bool {
	return input.Mode == "text" && metadataString(input.Metadata, "source") == "ecommerce-agent" && metadataString(input.Metadata, "stage") == "creative-directions"
}

// shrinkInlineVisionMedia replaces an inlined image with a smaller vision copy.
// The stored resource is untouched; only this request's payload changes.
func shrinkInlineVisionMedia(media *providerMedia, maxEdge int) {
	_, encoded, ok := splitDataURL(media.DataURL)
	if !ok {
		return
	}
	raw, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		return
	}
	smaller, smallerType, width, height, ok := downscaleVisionImageWithDims(raw, maxEdge)
	if !ok {
		return
	}
	media.DataURL = dataURL(smallerType, smaller)
	media.MimeType = smallerType
	media.Bytes = int64(len(smaller))
	media.Width = width
	media.Height = height
}
