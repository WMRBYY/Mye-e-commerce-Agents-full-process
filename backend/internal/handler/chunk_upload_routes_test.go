package handler

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"yingce/backend/internal/auth"
	"yingce/backend/internal/model"
	"yingce/backend/internal/platform"
	"yingce/backend/internal/repository"
	"yingce/backend/internal/service"

	"github.com/gin-gonic/gin"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
	_ "modernc.org/sqlite"
)

func TestChunkedUploadRoutesAreRegistered(t *testing.T) {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	group := router.Group("/api")
	RegisterChunkedUploadRoutes(group, &service.Service{})
	wanted := map[string]bool{
		"POST /api/resources/uploads":                  false,
		"PUT /api/resources/uploads/:id/chunks/:index": false,
		"POST /api/resources/uploads/:id/complete":     false,
	}
	for _, route := range router.Routes() {
		key := route.Method + " " + route.Path
		if _, exists := wanted[key]; exists {
			wanted[key] = true
		}
	}
	for route, found := range wanted {
		if !found {
			t.Errorf("route %s is not registered", route)
		}
	}
}

func TestChunkedUploadSupportsParallelChunksAnd4MBSize(t *testing.T) {
	gin.SetMode(gin.TestMode)
	db, err := gorm.Open(sqlite.Dialector{DriverName: "sqlite", DSN: "file:parallel_chunk_test?mode=memory&cache=shared"}, &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	sqlDB, _ := db.DB()
	sqlDB.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = sqlDB.Close() })
	if err := db.AutoMigrate(&model.User{}, &model.AuthSession{}, &model.SystemSetting{}, &model.Resource{}, &model.UploadReservation{}, &model.UserDailyUploadUsage{}, &model.UserStorageGrant{}, &model.UserStorageState{}, &model.StorageLocation{}, &model.UserOSSSetting{}, &model.UserDailyActivity{}); err != nil {
		t.Fatal(err)
	}
	user := model.User{ID: "chunk-par-user", Username: "chunkpar", Status: model.UserStatusActive}
	if err := db.Create(&user).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&model.AuthSession{ID: "chunk-par-session", UserID: user.ID, TokenHash: auth.HashToken("par-token"), ExpiresAt: time.Now().Add(time.Hour)}).Error; err != nil {
		t.Fatal(err)
	}
	policy := platform.DefaultRuntimePolicy()
	policy.Resource.ResourceUploadMB = 64
	rawPolicy, _ := json.Marshal(policy)
	if err := db.Create(&model.SystemSetting{Key: "runtime_policy", ValueJSON: string(rawPolicy)}).Error; err != nil {
		t.Fatal(err)
	}
	repo := repository.New(db)
	svc := service.New(repo, t.TempDir())
	previous := runtimeService
	ConfigureRuntime(svc)
	t.Cleanup(func() { runtimeService = previous })

	router := gin.New()
	RegisterChunkedUploadRoutes(router.Group("/api"), svc)
	cookie := &http.Cookie{Name: service.SessionCookieName, Value: "chunk-par-session.par-token"}

	// Build a 10 MB payload -> 3 chunks with 4 MB chunk size (4 + 4 + 2 MB).
	totalSize := 10 << 20
	payload := make([]byte, totalSize)
	for i := range payload {
		payload[i] = byte((i*31 + 7) & 0xff)
	}
	startBody := fmt.Sprintf(`{"fileName":"parallel.mp4","kind":"video","size":%d}`, totalSize)
	startReq := httptest.NewRequest(http.MethodPost, "/api/resources/uploads", bytes.NewBufferString(startBody))
	startReq.Header.Set("Content-Type", "application/json")
	startReq.AddCookie(cookie)
	startW := httptest.NewRecorder()
	router.ServeHTTP(startW, startReq)
	if startW.Code != http.StatusOK {
		t.Fatalf("start upload failed: %d %s", startW.Code, startW.Body.String())
	}
	var startResp struct {
		Data struct {
			UploadID   string `json:"uploadId"`
			ChunkSize  int    `json:"chunkSize"`
			ChunkCount int    `json:"chunkCount"`
		} `json:"data"`
	}
	if err := json.Unmarshal(startW.Body.Bytes(), &startResp); err != nil {
		t.Fatal(err)
	}
	if startResp.Data.ChunkSize != 4<<20 {
		t.Fatalf("expected 4MB chunk size, got %d", startResp.Data.ChunkSize)
	}
	if startResp.Data.ChunkCount != 3 {
		t.Fatalf("expected 3 chunks, got %d", startResp.Data.ChunkCount)
	}
	t.Cleanup(func() {
		if sess := takeChunkSession(startResp.Data.UploadID); sess != nil {
			sess.mu.Lock()
			dropChunkSession(startResp.Data.UploadID)
			sess.mu.Unlock()
		}
	})

	// Upload all 3 chunks concurrently.
	var wg sync.WaitGroup
	errCh := make(chan error, 3)
	for idx := 0; idx < startResp.Data.ChunkCount; idx++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			start := i * startResp.Data.ChunkSize
			end := start + startResp.Data.ChunkSize
			if end > totalSize {
				end = totalSize
			}
			req := httptest.NewRequest(http.MethodPut, fmt.Sprintf("/api/resources/uploads/%s/chunks/%d", startResp.Data.UploadID, i), bytes.NewReader(payload[start:end]))
			req.Header.Set("Content-Type", "application/octet-stream")
			req.AddCookie(cookie)
			w := httptest.NewRecorder()
			router.ServeHTTP(w, req)
			if w.Code != http.StatusOK {
				errCh <- fmt.Errorf("chunk %d failed: %d %s", i, w.Code, w.Body.String())
			}
		}(idx)
	}
	wg.Wait()
	close(errCh)
	for e := range errCh {
		t.Fatal(e)
	}

	// Verify complete rejects while inFlight > 0.
	sess := takeChunkSession(startResp.Data.UploadID)
	if sess == nil {
		t.Fatal("expected active chunk session")
	}
	sess.mu.Lock()
	sess.inFlight = 1
	sess.mu.Unlock()
	conflictReq := httptest.NewRequest(http.MethodPost, fmt.Sprintf("/api/resources/uploads/%s/complete", startResp.Data.UploadID), nil)
	conflictReq.AddCookie(cookie)
	conflictW := httptest.NewRecorder()
	router.ServeHTTP(conflictW, conflictReq)
	if conflictW.Code != http.StatusConflict {
		t.Fatalf("expected 409 when inFlight>0, got %d %s", conflictW.Code, conflictW.Body.String())
	}
	sess.mu.Lock()
	sess.inFlight = 0
	sess.mu.Unlock()

	// Complete and verify exact byte reassembly.
	doneReq := httptest.NewRequest(http.MethodPost, fmt.Sprintf("/api/resources/uploads/%s/complete", startResp.Data.UploadID), nil)
	doneReq.AddCookie(cookie)
	doneW := httptest.NewRecorder()
	router.ServeHTTP(doneW, doneReq)
	if doneW.Code != http.StatusOK {
		t.Fatalf("complete failed: %d %s", doneW.Code, doneW.Body.String())
	}
	var doneResp struct {
		Data struct {
			Resource model.Resource `json:"resource"`
		} `json:"data"`
	}
	if err := json.Unmarshal(doneW.Body.Bytes(), &doneResp); err != nil {
		t.Fatal(err)
	}
	if doneResp.Data.Resource.Size != int64(totalSize) || doneResp.Data.Resource.Status != model.ResourceStatusReady {
		t.Fatalf("unexpected resource: %+v", doneResp.Data.Resource)
	}
	stored, reader, err := svc.OpenResource(user.ID, doneResp.Data.Resource.ID)
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close()
	gotBytes, err := io.ReadAll(reader)
	if err != nil {
		t.Fatal(err)
	}
	if stored.Size != int64(totalSize) || !bytes.Equal(gotBytes, payload) {
		t.Fatalf("reassembled payload mismatch: got %d bytes", len(gotBytes))
	}
}
