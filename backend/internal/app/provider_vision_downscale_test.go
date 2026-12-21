package app

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"yingce/backend/internal/model"
)

func TestCloudAgentVisionShrinks4KImageUnderRoomy20MBModelLimit(t *testing.T) {
	t.Setenv("CANVAS_ALLOWED_PRIVATE_UPSTREAM_HOSTS", "127.0.0.1")
	s, db, _ := cloudAgentVisionFixture(t)

	// Simulate production 20 MB channel limit (e.g. maxImageBytes=20971520) with a
	// 3840x2160 PNG under 20 MB that previously bypassed compressImageForTextModel
	// and sent >20 MB of raw Base64 over the 3 Mbps outbound link.
	capability := DefaultModelCapabilityConfigForModel(string(model.ChannelInterfaceChatCompletion), "text-test")
	capability.Text.References.MaxImages = 4
	capability.Text.References.MaxImageBytes = 20 << 20
	if err := db.Model(&model.ChannelModel{}).Where("id = ?", "cm").Update("capability_config_json", mustEncodeModelCapabilityConfig(t, capability)).Error; err != nil {
		t.Fatal(err)
	}

	// Realistic ~16–18 MB 3840x2160 opaque PNG matching production gpt-image-2.5 4K output.
	originalBytes := textModelTestNoisyPNG(t, 3840, 2160, false)
	if len(originalBytes) < 10<<20 || int64(len(originalBytes)) >= 30<<20 {
		t.Fatalf("expected realistic multi-megabyte 4K PNG, got %d bytes", len(originalBytes))
	}
	capability.Text.References.MaxImageBytes = int64(len(originalBytes)) + (4 << 20)
	if err := db.Model(&model.ChannelModel{}).Where("id = ?", "cm").Update("capability_config_json", mustEncodeModelCapabilityConfig(t, capability)).Error; err != nil {
		t.Fatal(err)
	}
	resourcePath := filepath.Join(s.dataDir, "resources", "ref-one.png")
	if err := os.WriteFile(resourcePath, originalBytes, 0600); err != nil {
		t.Fatal(err)
	}
	if err := db.Model(&model.Resource{}).Where("id = ?", "ref-one").Updates(map[string]any{
		"size": len(originalBytes), "width": 3840, "height": 2160,
	}).Error; err != nil {
		t.Fatal(err)
	}

	received := make(chan string, 2)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Messages []map[string]any `json:"messages"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Error(err)
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		var imageURL string
		for _, message := range body.Messages {
			parts, _ := message["content"].([]any)
			for _, value := range parts {
				part, _ := value.(map[string]any)
				if imgPart, ok := part["image_url"].(map[string]any); ok {
					imageURL = stringField(imgPart, "url")
				}
			}
		}
		received <- imageURL
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"choices":[{"message":{"content":"4k inspected fast","tool_calls":[]}}]}`))
	}))
	defer server.Close()

	var payloads []string
	for _, isAgent := range []bool{true, false} {
		input := cloudAgentVisionInput(t, s, "cat")
		input.Config.BaseURL = server.URL
		stream := false
		input.TextOptions.Stream = &stream
		if !isAgent {
			input.AgentRequests = nil
		}
		taskJSON, err := json.Marshal(input)
		if err != nil {
			t.Fatal(err)
		}
		res, err := s.processCanvasGenerationTask(context.Background(), "user", "agent-canvas", "canvas_text", "", string(taskJSON))
		if err != nil {
			t.Fatalf("isAgent=%v: %v", isAgent, err)
		}
		if res["text"] != "4k inspected fast" {
			t.Fatalf("isAgent=%v: unexpected response %+v", isAgent, res)
		}
		imageURL := <-received
		if !strings.HasPrefix(imageURL, "data:image/jpeg;base64,") {
			t.Fatalf("isAgent=%v: expected downscaled JPEG data URL, got prefix %q", isAgent, imageURL[:min(len(imageURL), 40)])
		}
		encoded := strings.TrimPrefix(imageURL, "data:image/jpeg;base64,")
		decodedBytes, err := base64.StdEncoding.DecodeString(encoded)
		if err != nil {
			t.Fatal(err)
		}
		if len(decodedBytes) >= len(originalBytes)/4 || len(decodedBytes) > 1024*1024 {
			t.Fatalf("isAgent=%v: expected compact JPEG (<1 MiB), got %d bytes (original %d)", isAgent, len(decodedBytes), len(originalBytes))
		}
		decodedImg := decodedImage(t, decodedBytes)
		if decodedImg.Bounds().Dx() != 1568 || decodedImg.Bounds().Dy() != 882 {
			t.Fatalf("isAgent=%v: expected 1568x882 scaled image, got %dx%d", isAgent, decodedImg.Bounds().Dx(), decodedImg.Bounds().Dy())
		}
		payloads = append(payloads, imageURL)
	}

	if payloads[0] != payloads[1] {
		t.Fatal("agent inspection and connected text node must receive identical downscaled pixels")
	}
	onDisk, err := os.ReadFile(resourcePath)
	if err != nil || !bytes.Equal(onDisk, originalBytes) {
		t.Fatal("stored 4K resource on disk was modified")
	}
}

func TestDownscaleVisionImagePreservesCleanCutoutAlphaAndFlattensHeavyAlphaToWhite(t *testing.T) {
	// 1. Sparse transparent cutout (e.g. image_layer_split layer) scales to <=1568px
	// and stays under 400 KiB as PNG, preserving true alpha transparency.
	cutout := image.NewNRGBA(image.Rect(0, 0, 2400, 1800))
	for y := 600; y < 1200; y++ {
		for x := 900; x < 1500; x++ {
			cutout.SetNRGBA(x, y, color.NRGBA{R: 30, G: 60, B: 120, A: 255})
		}
	}
	var cutoutBuf bytes.Buffer
	if err := png.Encode(&cutoutBuf, cutout); err != nil {
		t.Fatal(err)
	}
	smaller, mimeType, w, h, ok := downscaleVisionImageWithDims(cutoutBuf.Bytes(), textModelImageMaxEdge)
	if !ok || mimeType != "image/png" || w != 1568 || h != 1176 {
		t.Fatalf("expected clean transparent cutout to stay PNG at 1568x1176, got ok=%v mime=%s %dx%d", ok, mimeType, w, h)
	}
	decodedCutout := decodedImage(t, smaller)
	if _, _, _, a := decodedCutout.At(10, 10).RGBA(); a != 0 {
		t.Fatalf("expected transparent corner to stay alpha=0, got %d", a)
	}

	// 2. Heavy noisy transparent PNG (>400 KiB even after scaling) flattens onto white JPEG.
	noisyAlpha := textModelTestNoisyPNG(t, 2000, 1500, true)
	heavySmaller, heavyMIME, hw, hh, ok := downscaleVisionImageWithDims(noisyAlpha, textModelImageMaxEdge)
	if !ok || heavyMIME != "image/jpeg" || hw != 1568 || hh != 1176 {
		t.Fatalf("expected heavy transparent PNG to become 1568x1176 JPEG, got ok=%v mime=%s %dx%d", ok, heavyMIME, hw, hh)
	}
	decodedHeavy := decodedImage(t, heavySmaller)
	r, g, b, _ := decodedHeavy.At(10, 10).RGBA()
	if r>>8 < 220 || g>>8 < 220 || b>>8 < 220 {
		t.Fatalf("expected transparent corner flattened to white, got RGB(%d,%d,%d)", r>>8, g>>8, b>>8)
	}
	// 3. Large 4K UI screenshot with solid panels + noisy preview card shrinks
	// cleanly to 1568x882 and fewer bytes than the 4K original.
	flat := image.NewRGBA(image.Rect(0, 0, 3840, 2160))
	for y := 0; y < 2160; y++ {
		for x := 0; x < 3840; x++ {
			if x > 400 && x < 2000 && y > 300 && y < 1500 {
				flat.SetRGBA(x, y, color.RGBA{
					R: uint8((x*97 + y*131 + (x*y)%251) & 0xff),
					G: uint8((x*53 + y*193 + (x+y*7)%239) & 0xff),
					B: uint8((x*149 + y*71 + (x*3+y)%241) & 0xff),
					A: 255,
				})
			} else {
				flat.SetRGBA(x, y, color.RGBA{R: 24, G: 26, B: 32, A: 255})
			}
		}
	}
	var flatBuf bytes.Buffer
	if err := png.Encode(&flatBuf, flat); err != nil {
		t.Fatal(err)
	}
	flatSmaller, flatMIME, fw, fh, ok := downscaleVisionImageWithDims(flatBuf.Bytes(), textModelImageMaxEdge)
	if !ok || fw != 1568 || fh != 882 || len(flatSmaller) >= flatBuf.Len() {
		t.Fatalf("expected 4K UI screenshot PNG to shrink to 1568x882 (<%d bytes), got ok=%v mime=%s %dx%d %d bytes", flatBuf.Len(), ok, flatMIME, fw, fh, len(flatSmaller))
	}
}

func TestEcommerceDirectionsVisionUses1024MaxEdgeForResourceAndInlineData(t *testing.T) {
	s, db := textModelTestService(t)
	noisy := textModelTestNoisyPNG(t, 2000, 1500, false)
	textModelTestResource(t, s, db, "ecom-big", noisy)

	input := canvasGenerationInput{
		Mode:     "text",
		Metadata: map[string]any{"source": "ecommerce-agent", "stage": "creative-directions"},
		ReferenceImages: []providerMedia{
			{StorageKey: "resource:ecom-big", MimeType: "image/png"},
			{DataURL: dataURL("image/png", noisy), MimeType: "image/png"},
		},
	}
	if err := s.hydrateGenerationMedia("user", &input, providerMediaHydrationPolicy{}); err != nil {
		t.Fatal(err)
	}
	for i, media := range input.ReferenceImages {
		if media.MimeType != "image/jpeg" || media.Width != 1024 || media.Height != 768 {
			t.Fatalf("image[%d]: expected 1024x768 image/jpeg, got %s %dx%d", i, media.MimeType, media.Width, media.Height)
		}
	}
}
