package handler

import (
	"crypto/sha256"
	_ "embed"
	"encoding/hex"
	"fmt"
	"net/http"
	"sync"

	"yingce/backend/internal/service"

	"github.com/gin-gonic/gin"
)

//go:embed assets/meiye-marketing-assistant.zip
var marketingAssistantExtensionZip []byte

var (
	marketingExtensionShaOnce sync.Once
	marketingExtensionShaHex  string
)

func marketingAssistantExtensionSha256() string {
	marketingExtensionShaOnce.Do(func() {
		sum := sha256.Sum256(marketingAssistantExtensionZip)
		marketingExtensionShaHex = hex.EncodeToString(sum[:])
	})
	return marketingExtensionShaHex
}

func marketingAssistantExtensionFileName() string {
	return fmt.Sprintf("meiye-marketing-assistant-v%s.zip", service.MarketingExtensionCurrentVersion)
}

func buildMarketingExtensionReleaseInfo() gin.H {
	return gin.H{
		"latestVersion":     service.MarketingExtensionCurrentVersion,
		"minVersion":        service.MarketingExtensionMinVersion,
		"releaseDate":       "2026-12-19",
		"highlights":        service.MarketingExtensionReleaseHighlights,
		"packageFileName":   marketingAssistantExtensionFileName(),
		"packageSizeBytes":  len(marketingAssistantExtensionZip),
		"packageSha256":     marketingAssistantExtensionSha256(),
		"downloadUrl":       "/api/marketing/extension/download",
		"authedDownloadUrl": "/api/marketing/extension-package",
		"forceUpdate":       false,
	}
}

func serveMarketingAssistantExtensionZip(c *gin.Context, svc *service.Service) {
	if _, err := currentUser(c, svc); err != nil {
		failService(c, err)
		return
	}
	c.Header("Cache-Control", "private, max-age=300")
	c.Header("X-Content-Type-Options", "nosniff")
	c.Header("X-Meiye-Extension-Version", service.MarketingExtensionCurrentVersion)
	c.Header("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, marketingAssistantExtensionFileName()))
	c.Data(http.StatusOK, "application/zip", marketingAssistantExtensionZip)
}

func serveMarketingAssistantExtensionZipPublic(c *gin.Context) {
	c.Header("Cache-Control", "public, max-age=300")
	c.Header("X-Content-Type-Options", "nosniff")
	c.Header("X-Meiye-Extension-Version", service.MarketingExtensionCurrentVersion)
	c.Header("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, marketingAssistantExtensionFileName()))
	c.Data(http.StatusOK, "application/zip", marketingAssistantExtensionZip)
}
