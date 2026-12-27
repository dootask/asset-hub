package httpapi_test

import (
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/xuri/excelize/v2"

	"github.com/dootask/asset-hub/internal/auth"
	"github.com/dootask/asset-hub/internal/config"
	"github.com/dootask/asset-hub/internal/db"
	"github.com/dootask/asset-hub/internal/httpapi"
	"github.com/dootask/asset-hub/internal/repo"
	"github.com/dootask/asset-hub/internal/service"
)

const (
	adminToken    = "dta_admin_token"
	approverToken = "dta_approver_token"
	userToken     = "dta_user_token"
	otherToken    = "dta_other_token"
	cronSecret    = "super-secret-cron-token"
)

type testEnv struct {
	srv       *httpapi.Server
	store     *repo.Store
	cfg       *config.Config
	staticDir string
	cleanup   func()
}

func newTestEnv(t *testing.T, skipSeed bool) *testEnv {
	t.Helper()
	dir := t.TempDir()
	staticDir := filepath.Join(dir, "static")
	assetsDir := filepath.Join(staticDir, "assets")
	if err := os.MkdirAll(assetsDir, 0o755); err != nil {
		t.Fatalf("mkdir static: %v", err)
	}

	// Write index.html + gzip + fake brotli payload for content negotiation testing
	indexHTML := []byte("<!doctype html><html><body>Asset Hub SPA</body></html>")
	_ = os.WriteFile(filepath.Join(staticDir, "index.html"), indexHTML, 0o644)
	_ = os.WriteFile(filepath.Join(staticDir, "index.html.br"), []byte("br-index"), 0o644)
	_ = os.WriteFile(filepath.Join(staticDir, "index.html.gz"), gzipBytes(indexHTML), 0o644)

	jsContent := []byte("console.log('asset-hub');")
	_ = os.WriteFile(filepath.Join(assetsDir, "main.hash123.js"), jsContent, 0o644)
	_ = os.WriteFile(filepath.Join(assetsDir, "main.hash123.js.br"), []byte("br-js"), 0o644)
	_ = os.WriteFile(filepath.Join(assetsDir, "main.hash123.js.gz"), gzipBytes(jsContent), 0o644)

	cfg := &config.Config{
		Port:            "3000",
		Env:             "test",
		DBPath:          filepath.Join(dir, "asset-hub.db"),
		SkipSeed:        skipSeed,
		BackupDir:       filepath.Join(dir, "backups"),
		UploadDir:       filepath.Join(dir, "uploads"),
		StaticDir:       staticDir,
		AdminUserIDs:    []int64{1},
		ApproverUserIDs: []int64{2},
		Version:         "0.3.0",
		ReleasedAt:      "2026-12-27",
		Edition:         "Community",
		Plan:            "Community",
		ChangelogURL:    "https://github.com/dootask/asset-hub/releases",
		CronSecret:      cronSecret,
		CronSchedule:    "0 * * * *",
		CronDisabled:    true,
	}

	database, err := db.Open(db.Options{Path: cfg.DBPath, SkipSeed: cfg.SkipSeed})
	if err != nil {
		t.Fatalf("db.Open: %v", err)
	}

	store := repo.NewStore(database, cfg, nil)
	verifier := func(_ context.Context, token string, _ *http.Request) (*auth.RequestUser, error) {
		switch token {
		case adminToken:
			return &auth.RequestUser{ID: "1", NumericID: 1, Nickname: "Admin", Email: "admin@test.local", IsSystemAdmin: true}, nil
		case approverToken:
			return &auth.RequestUser{ID: "2", NumericID: 2, Nickname: "Approver", Email: "approver@test.local"}, nil
		case userToken:
			return &auth.RequestUser{ID: "3", NumericID: 3, Nickname: "Employee", Email: "emp@test.local"}, nil
		case otherToken:
			return &auth.RequestUser{ID: "4", NumericID: 4, Nickname: "Other", Email: "other@test.local"}, nil
		default:
			return nil, nil
		}
	}
	authenticator := auth.NewAuthenticator(cfg, verifier)
	botSvc := service.NewNotifyBotService(store)
	srv := httpapi.NewServer(cfg, store, authenticator, botSvc)

	return &testEnv{
		srv:       srv,
		store:     store,
		cfg:       cfg,
		staticDir: staticDir,
		cleanup: func() {
			_ = database.Close()
		},
	}
}

func gzipBytes(in []byte) []byte {
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	_, _ = gz.Write(in)
	_ = gz.Close()
	return buf.Bytes()
}

func (e *testEnv) doJSON(method, path, token string, body any) *httptest.ResponseRecorder {
	var reader io.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		reader = bytes.NewReader(b)
	}
	req := httptest.NewRequest(method, path, reader)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	rec := httptest.NewRecorder()
	e.srv.ServeHTTP(rec, req)
	return rec
}

func TestGlobalStrict401AndAdmin403Gates(t *testing.T) {
	env := newTestEnv(t, false)
	defer env.cleanup()

	// Health check is public on both prefixes
	for _, p := range []string{"/api/health", "/apps/asset-hub/api/health"} {
		rec := env.doJSON(http.MethodGet, p, "", nil)
		if rec.Code != http.StatusOK {
			t.Fatalf("GET %s expected 200, got %d", p, rec.Code)
		}
	}

	// All business read & write routes must strictly return 401 when unauthenticated or invalid token
	protected := []struct{ method, path string }{
		{http.MethodGet, "/api/me"},
		{http.MethodGet, "/apps/asset-hub/api/me"},
		{http.MethodGet, "/api/assets"},
		{http.MethodGet, "/apps/asset-hub/api/assets"},
		{http.MethodPost, "/api/assets"},
		{http.MethodGet, "/api/assets/AST-001"},
		{http.MethodPut, "/api/assets/AST-001"},
		{http.MethodDelete, "/api/assets/AST-001"},
		{http.MethodGet, "/api/assets/deleted"},
		{http.MethodGet, "/api/assets/categories"},
		{http.MethodPost, "/api/assets/categories"},
		{http.MethodGet, "/api/assets/export"},
		{http.MethodPost, "/api/assets/import"},
		{http.MethodGet, "/api/assets/inventory-tasks"},
		{http.MethodGet, "/api/assets/borrows/overdue"},
		{http.MethodPost, "/api/assets/borrows/overdue"},
		{http.MethodGet, "/api/approvals"},
		{http.MethodPost, "/api/approvals"},
		{http.MethodGet, "/api/consumables"},
		{http.MethodPost, "/api/consumables"},
		{http.MethodGet, "/api/consumables/alerts"},
		{http.MethodGet, "/api/consumables/operations"},
		{http.MethodGet, "/api/config/approvals"},
		{http.MethodGet, "/api/config/operations"},
		{http.MethodGet, "/api/reports/overview"},
		{http.MethodGet, "/api/reports/summary"},
		{http.MethodGet, "/api/system/config"},
		{http.MethodGet, "/api/system/companies"},
		{http.MethodGet, "/api/system/roles"},
		{http.MethodGet, "/api/system/backups"},
		{http.MethodGet, "/api/system/report-views"},
		{http.MethodGet, "/api/system/settings/alerts"},
		{http.MethodGet, "/api/system/version"},
		{http.MethodPost, "/api/downloads"},
		{http.MethodPost, "/api/uploads"},
	}

	for _, tc := range protected {
		// No token
		rec := env.doJSON(tc.method, tc.path, "", map[string]any{})
		if rec.Code != http.StatusUnauthorized {
			t.Errorf("[no token] %s %s expected 401, got %d (%s)", tc.method, tc.path, rec.Code, rec.Body.String())
		}
		// Invalid token
		rec2 := env.doJSON(tc.method, tc.path, "dta_invalid_xyz", map[string]any{})
		if rec2.Code != http.StatusUnauthorized {
			t.Errorf("[invalid token] %s %s expected 401, got %d (%s)", tc.method, tc.path, rec2.Code, rec2.Body.String())
		}
	}

	// Admin endpoints must return 403 for authenticated regular user
	adminRoutes := []struct{ method, path string }{
		{http.MethodPost, "/api/assets"},
		{http.MethodPut, "/api/assets/AST-001"},
		{http.MethodDelete, "/api/assets/AST-001"},
		{http.MethodGet, "/api/assets/deleted"},
		{http.MethodPost, "/api/assets/categories"},
		{http.MethodGet, "/api/assets/inventory-tasks"},
		{http.MethodGet, "/api/assets/borrows/overdue"},
		{http.MethodPost, "/api/assets/borrows/overdue"},
		{http.MethodPost, "/api/consumables"},
		{http.MethodGet, "/api/consumables/deleted"},
		{http.MethodPost, "/api/consumables/categories"},
		{http.MethodGet, "/api/consumables/inventory"},
		{http.MethodGet, "/api/system/config"},
		{http.MethodPost, "/api/system/companies"},
		{http.MethodPost, "/api/system/roles"},
		{http.MethodGet, "/api/system/backups"},
		{http.MethodGet, "/api/system/report-views"},
		{http.MethodGet, "/api/system/settings/alerts"},
		{http.MethodPut, "/api/config/approvals/purchase"},
		{http.MethodPut, "/api/config/operations/purchase"},
	}
	for _, tc := range adminRoutes {
		rec := env.doJSON(tc.method, tc.path, userToken, map[string]any{})
		if rec.Code != http.StatusForbidden {
			t.Errorf("[non-admin] %s %s expected 403, got %d (%s)", tc.method, tc.path, rec.Code, rec.Body.String())
		}
	}

	// Cron secret bypasses user token for POST /api/assets/borrows/overdue
	req := httptest.NewRequest(http.MethodPost, "/apps/asset-hub/api/assets/borrows/overdue", nil)
	req.Header.Set("X-Cron-Secret", cronSecret)
	rec := httptest.NewRecorder()
	env.srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("cron overdue endpoint expected 200, got %d (%s)", rec.Code, rec.Body.String())
	}

	// /api/me returns user and role flags
	meRec := env.doJSON(http.MethodGet, "/apps/asset-hub/api/me", adminToken, nil)
	if meRec.Code != http.StatusOK {
		t.Fatalf("GET /api/me expected 200, got %d", meRec.Code)
	}
	var meResp struct {
		Data struct {
			ID      int64 `json:"id"`
			IsAdmin bool  `json:"isAdmin"`
		} `json:"data"`
	}
	_ = json.Unmarshal(meRec.Body.Bytes(), &meResp)
	if meResp.Data.ID != 1 || !meResp.Data.IsAdmin {
		t.Fatalf("unexpected /api/me response: %s", meRec.Body.String())
	}
}

func TestCoreAssetApprovalConsumableAndBackupFlows(t *testing.T) {
	env := newTestEnv(t, false)
	defer env.cleanup()

	// 1. Create asset with auto-generated assetNo from Laptop prefix ("LAP")
	rec := env.doJSON(http.MethodPost, "/apps/asset-hub/api/assets", adminToken, map[string]any{
		"name":               "ThinkPad X1 Carbon",
		"category":           "Laptop",
		"status":             "idle",
		"companyCode":        "HITOSEA",
		"owner":              "IT Dept",
		"location":           "Shanghai",
		"purchaseDate":       "2026-01-10",
		"purchasePriceCents": 1299900,
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("create asset expected 201, got %d: %s", rec.Code, rec.Body.String())
	}
	var createdAsset struct {
		Data struct {
			ID      string `json:"id"`
			AssetNo string `json:"assetNo"`
		} `json:"data"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &createdAsset)
	if !strings.HasPrefix(createdAsset.Data.AssetNo, "LAP-") {
		t.Fatalf("expected LAP- prefix assetNo, got %q", createdAsset.Data.AssetNo)
	}

	// Soft-delete -> recycle bin -> restore -> verify restored assetNo
	delRec := env.doJSON(http.MethodDelete, "/api/assets/"+createdAsset.Data.ID, adminToken, map[string]any{
		"reason": "test cleanup",
	})
	if delRec.Code != http.StatusOK {
		t.Fatalf("delete asset expected 200, got %d: %s", delRec.Code, delRec.Body.String())
	}
	if getRec := env.doJSON(http.MethodGet, "/api/assets/"+createdAsset.Data.ID, adminToken, nil); getRec.Code != http.StatusNotFound {
		t.Fatalf("soft-deleted asset should return 404, got %d", getRec.Code)
	}
	if getDelRec := env.doJSON(http.MethodGet, "/api/assets/"+createdAsset.Data.ID+"?includeDeleted=1", adminToken, nil); getDelRec.Code != http.StatusOK {
		t.Fatalf("includeDeleted=1 should return 200 for admin, got %d", getDelRec.Code)
	}
	restoreRec := env.doJSON(http.MethodPost, "/api/assets/"+createdAsset.Data.ID+"/restore", adminToken, nil)
	if restoreRec.Code != http.StatusOK {
		t.Fatalf("restore asset expected 200, got %d: %s", restoreRec.Code, restoreRec.Body.String())
	}
	var restored struct {
		Data struct {
			AssetNo string `json:"assetNo"`
		} `json:"data"`
	}
	_ = json.Unmarshal(restoreRec.Body.Bytes(), &restored)
	if restored.Data.AssetNo != createdAsset.Data.AssetNo {
		t.Fatalf("expected restored assetNo %q, got %q", createdAsset.Data.AssetNo, restored.Data.AssetNo)
	}

	// 2. Approval flow: employee submits purchase request with newAsset & CC -> other user forbidden -> CC can read -> reassign -> approve
	apvRec := env.doJSON(http.MethodPost, "/apps/asset-hub/api/approvals", userToken, map[string]any{
		"type":      "purchase",
		"title":     "Buy Studio Display",
		"reason":    "Design team monitor",
		"applicant": map[string]any{"id": "3", "name": "Employee"},
		"approver":  map[string]any{"id": "2", "name": "Approver"},
		"cc":        []map[string]any{{"id": "4", "name": "Other"}},
		"metadata": map[string]any{
			"newAsset": map[string]any{
				"name":        "Apple Studio Display",
				"category":    "Other",
				"companyCode": "HITOSEA",
			},
			"operationTemplate": map[string]any{
				"values": map[string]any{"cost": "11499.00"},
			},
		},
	})
	if apvRec.Code != http.StatusCreated {
		t.Fatalf("create approval expected 201, got %d: %s", apvRec.Code, apvRec.Body.String())
	}
	var apvCreated struct {
		Data struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	_ = json.Unmarshal(apvRec.Body.Bytes(), &apvCreated)

	// CC recipient (user 4) can read detail
	if ccRec := env.doJSON(http.MethodGet, "/api/approvals/"+apvCreated.Data.ID+"/detail", otherToken, nil); ccRec.Code != http.StatusOK {
		t.Fatalf("CC recipient should read approval detail, got %d", ccRec.Code)
	}
	// Approver approves with syncPurchasePrice=true
	actRec := env.doJSON(http.MethodPost, "/api/approvals/"+apvCreated.Data.ID+"/actions", approverToken, map[string]any{
		"action":            "approve",
		"comment":           "Approved",
		"syncPurchasePrice": true,
	})
	if actRec.Code != http.StatusOK {
		t.Fatalf("approve expected 200, got %d: %s", actRec.Code, actRec.Body.String())
	}
	var approved struct {
		Data struct {
			Status  string  `json:"status"`
			AssetID *string `json:"assetId"`
		} `json:"data"`
	}
	_ = json.Unmarshal(actRec.Body.Bytes(), &approved)
	if approved.Data.Status != "approved" || approved.Data.AssetID == nil || *approved.Data.AssetID == "" {
		t.Fatalf("expected approved with auto-created assetId, got %s", actRec.Body.String())
	}
	// Verify auto-created asset has synced price 1149900 cents
	newAssetRec := env.doJSON(http.MethodGet, "/api/assets/"+*approved.Data.AssetID, adminToken, nil)
	if !strings.Contains(newAssetRec.Body.String(), "1149900") {
		t.Fatalf("expected synced purchasePriceCents 1149900, got %s", newAssetRec.Body.String())
	}

	// 3. Consumable operations & alert generation
	consOpRec := env.doJSON(http.MethodPost, "/api/consumables/CON-001/operations", adminToken, map[string]any{
		"type":          "outbound",
		"actor":         "Admin",
		"status":        "done",
		"quantityDelta": -20,
		"description":   "Team dispatch",
	})
	if consOpRec.Code != http.StatusCreated {
		t.Fatalf("consumable outbound expected 201, got %d: %s", consOpRec.Code, consOpRec.Body.String())
	}
	// Quantity dropped from 24 to 4 <= safetyStock 10 => low-stock alert created
	alertsRec := env.doJSON(http.MethodGet, "/api/consumables/alerts?status=open", adminToken, nil)
	if alertsRec.Code != http.StatusOK || !strings.Contains(alertsRec.Body.String(), "CON-001") {
		t.Fatalf("expected open low-stock alert for CON-001, got %d: %s", alertsRec.Code, alertsRec.Body.String())
	}

	// 4. Short download link: create with token, fetch anonymously
	dlCreate := env.doJSON(http.MethodPost, "/apps/asset-hub/api/downloads", adminToken, map[string]any{
		"path": "/apps/asset-hub/api/assets/export?lang=zh",
	})
	if dlCreate.Code != http.StatusOK {
		t.Fatalf("create download link expected 200, got %d: %s", dlCreate.Code, dlCreate.Body.String())
	}
	var dlResp struct {
		Data struct {
			URL string `json:"url"`
		} `json:"data"`
	}
	_ = json.Unmarshal(dlCreate.Body.Bytes(), &dlResp)
	dlFetch := env.doJSON(http.MethodGet, dlResp.Data.URL, "", nil)
	if dlFetch.Code != http.StatusOK || !strings.Contains(dlFetch.Header().Get("Content-Type"), "spreadsheetml") {
		t.Fatalf("anonymous download via short link expected 200 xlsx, got %d ct=%s", dlFetch.Code, dlFetch.Header().Get("Content-Type"))
	}

	// 5. Backup create, download, and restore
	bkRec := env.doJSON(http.MethodPost, "/api/system/backups", adminToken, map[string]any{"note": "test snap"})
	if bkRec.Code != http.StatusCreated {
		t.Fatalf("create backup expected 201, got %d: %s", bkRec.Code, bkRec.Body.String())
	}
	var bkResp struct {
		Data struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	_ = json.Unmarshal(bkRec.Body.Bytes(), &bkResp)
	bkRestore := env.doJSON(http.MethodPost, "/api/system/backups/"+bkResp.Data.ID+"/restore", adminToken, nil)
	if bkRestore.Code != http.StatusOK {
		t.Fatalf("restore backup expected 200, got %d: %s", bkRestore.Code, bkRestore.Body.String())
	}
}

func TestExcelImportAndExport(t *testing.T) {
	env := newTestEnv(t, false)
	defer env.cleanup()

	// Download asset template and parse it
	tplRec := env.doJSON(http.MethodGet, "/apps/asset-hub/api/assets/export/template?lang=zh", adminToken, nil)
	if tplRec.Code != http.StatusOK {
		t.Fatalf("template expected 200, got %d", tplRec.Code)
	}
	f, err := excelize.OpenReader(bytes.NewReader(tplRec.Body.Bytes()))
	if err != nil {
		t.Fatalf("open template xlsx: %v", err)
	}
	rows, err := f.GetRows(f.GetSheetName(0))
	if err != nil || len(rows) != 1 || rows[0][0] != "资产名称" {
		t.Fatalf("unexpected template rows: %v (err=%v)", rows, err)
	}

	// Append 1 valid row and upload to /api/assets/import
	sheet := f.GetSheetName(0)
	sampleRow := []any{"导入测试笔电", "IMP-001", "X1", "HITOSEA", "笔记本电脑", "使用中", "张三", "上海", "2026-02-01", "", "5999.50", "CNY", "batch"}
	for idx, val := range sampleRow {
		cell, _ := excelize.CoordinatesToCellName(idx+1, 2)
		_ = f.SetCellValue(sheet, cell, val)
	}
	var xlsxBuf bytes.Buffer
	_ = f.Write(&xlsxBuf)
	_ = f.Close()

	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	part, _ := mw.CreateFormFile("file", "import.xlsx")
	_, _ = part.Write(xlsxBuf.Bytes())
	_ = mw.WriteField("allOrNothing", "1")
	_ = mw.Close()

	req := httptest.NewRequest(http.MethodPost, "/apps/asset-hub/api/assets/import", &body)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	req.Header.Set("Authorization", "Bearer "+adminToken)
	rec := httptest.NewRecorder()
	env.srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("asset import expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
	var impResp struct {
		Data struct {
			Imported int `json:"imported"`
		} `json:"data"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &impResp)
	if impResp.Data.Imported != 1 {
		t.Fatalf("expected 1 imported asset, got %d (%s)", impResp.Data.Imported, rec.Body.String())
	}

	// Export assets and verify imported row is included
	expRec := env.doJSON(http.MethodGet, "/apps/asset-hub/api/assets/export?lang=en&search=IMP-001", adminToken, nil)
	if expRec.Code != http.StatusOK {
		t.Fatalf("asset export expected 200, got %d", expRec.Code)
	}
	ef, err := excelize.OpenReader(bytes.NewReader(expRec.Body.Bytes()))
	if err != nil {
		t.Fatalf("open exported xlsx: %v", err)
	}
	defer ef.Close()
	expRows, _ := ef.GetRows(ef.GetSheetName(0))
	if len(expRows) != 2 || expRows[1][1] != "IMP-001" || expRows[1][10] != "5999.50" {
		t.Fatalf("unexpected exported rows: %v", expRows)
	}
}

func TestStaticHeadersPrecompressionAndPathTraversal(t *testing.T) {
	env := newTestEnv(t, true)
	defer env.cleanup()

	// 1. Hashed asset with Brotli negotiation + immutable cache
	req := httptest.NewRequest(http.MethodGet, "/apps/asset-hub/assets/main.hash123.js", nil)
	req.Header.Set("Accept-Encoding", "gzip, br")
	rec := httptest.NewRecorder()
	env.srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("asset expected 200, got %d", rec.Code)
	}
	if rec.Header().Get("Content-Encoding") != "br" {
		t.Fatalf("expected Content-Encoding: br, got %q", rec.Header().Get("Content-Encoding"))
	}
	if !strings.Contains(rec.Header().Get("Vary"), "Accept-Encoding") {
		t.Fatalf("expected Vary: Accept-Encoding, got %q", rec.Header().Get("Vary"))
	}
	if rec.Header().Get("Cache-Control") != "public, max-age=31536000, immutable" {
		t.Fatalf("unexpected Cache-Control: %q", rec.Header().Get("Cache-Control"))
	}

	// 2. Hashed asset with Gzip negotiation
	reqGz := httptest.NewRequest(http.MethodGet, "/assets/main.hash123.js", nil)
	reqGz.Header.Set("Accept-Encoding", "gzip")
	recGz := httptest.NewRecorder()
	env.srv.ServeHTTP(recGz, reqGz)
	if recGz.Code != http.StatusOK || recGz.Header().Get("Content-Encoding") != "gzip" {
		t.Fatalf("expected 200 gzip, got %d enc=%q", recGz.Code, recGz.Header().Get("Content-Encoding"))
	}

	// 3. SPA route fallback -> index.html with Cache-Control: no-cache
	reqSPA := httptest.NewRequest(http.MethodGet, "/apps/asset-hub/zh/assets/list", nil)
	recSPA := httptest.NewRecorder()
	env.srv.ServeHTTP(recSPA, reqSPA)
	if recSPA.Code != http.StatusOK {
		t.Fatalf("SPA route expected 200, got %d", recSPA.Code)
	}
	if recSPA.Header().Get("Cache-Control") != "no-cache" {
		t.Fatalf("SPA route expected Cache-Control: no-cache, got %q", recSPA.Header().Get("Cache-Control"))
	}
	if !strings.Contains(recSPA.Body.String(), "Asset Hub SPA") {
		t.Fatalf("expected SPA index.html body, got %q", recSPA.Body.String())
	}

	// 4. Locale & message card redirects
	reqCard := httptest.NewRequest(http.MethodGet, "/apps/asset-hub/zh?asset=AST-001&theme=dark", nil)
	recCard := httptest.NewRecorder()
	env.srv.ServeHTTP(recCard, reqCard)
	if recCard.Code != http.StatusTemporaryRedirect || recCard.Header().Get("Location") != "/apps/asset-hub/zh/assets/AST-001?theme=dark" {
		t.Fatalf("card redirect failed: code=%d loc=%q", recCard.Code, recCard.Header().Get("Location"))
	}

	// 5. Missing static assets -> 404 + Cache-Control: no-store
	for _, p := range []string{"/apps/asset-hub/assets/missing.js", "/apps/asset-hub/missing.png"} {
		r404 := httptest.NewRequest(http.MethodGet, p, nil)
		w404 := httptest.NewRecorder()
		env.srv.ServeHTTP(w404, r404)
		if w404.Code != http.StatusNotFound || w404.Header().Get("Cache-Control") != "no-store" {
			t.Fatalf("missing asset %s expected 404 + no-store, got %d cc=%q", p, w404.Code, w404.Header().Get("Cache-Control"))
		}
	}

	// 6. Path traversal -> 400 + Cache-Control: no-store
	for _, p := range []string{"/apps/asset-hub/assets/../../etc/passwd", "/apps/asset-hub/%2e%2e/secret"} {
		r400 := httptest.NewRequest(http.MethodGet, p, nil)
		w400 := httptest.NewRecorder()
		env.srv.ServeHTTP(w400, r400)
		if w400.Code != http.StatusBadRequest || w400.Header().Get("Cache-Control") != "no-store" {
			t.Fatalf("path traversal %s expected 400 + no-store, got %d cc=%q", p, w400.Code, w400.Header().Get("Cache-Control"))
		}
	}
}

func TestConsumableInventoryUploadsReportsAndCompanies(t *testing.T) {
	env := newTestEnv(t, false)
	defer env.cleanup()

	// 1. Consumable inventory task -> record entry -> auto-completes
	invCreate := env.doJSON(http.MethodPost, "/api/consumables/inventory", adminToken, map[string]any{
		"name":  "Q4 Stock Check",
		"owner": "Admin",
	})
	if invCreate.Code != http.StatusCreated {
		t.Fatalf("create consumable inventory expected 201, got %d: %s", invCreate.Code, invCreate.Body.String())
	}
	var invResp struct {
		Data struct {
			ID      string `json:"id"`
			Entries []struct {
				ID string `json:"id"`
			} `json:"entries"`
		} `json:"data"`
	}
	_ = json.Unmarshal(invCreate.Body.Bytes(), &invResp)
	if len(invResp.Data.Entries) < 2 {
		t.Fatalf("expected >= 2 inventory entries, got %d", len(invResp.Data.Entries))
	}
	updates := make([]map[string]any, 0, len(invResp.Data.Entries))
	for _, e := range invResp.Data.Entries {
		updates = append(updates, map[string]any{
			"id":             e.ID,
			"actualQuantity": 20,
			"actualReserved": 0,
			"note":           "counted",
		})
	}
	invUpd := env.doJSON(http.MethodPut, "/api/consumables/inventory/"+invResp.Data.ID, adminToken, map[string]any{
		"entries": updates,
	})
	if invUpd.Code != http.StatusOK || !strings.Contains(invUpd.Body.String(), `"status":"completed"`) {
		t.Fatalf("expected completed inventory task, got %d: %s", invUpd.Code, invUpd.Body.String())
	}

	// 2. Upload file (requires auth) -> public GET preview works anonymously
	var upBody bytes.Buffer
	mw := multipart.NewWriter(&upBody)
	part, _ := mw.CreateFormFile("file", "note.txt")
	_, _ = part.Write([]byte("hello attachment"))
	_ = mw.Close()
	upReq := httptest.NewRequest(http.MethodPost, "/apps/asset-hub/api/uploads", &upBody)
	upReq.Header.Set("Content-Type", mw.FormDataContentType())
	upReq.Header.Set("Authorization", "Bearer "+userToken)
	upRec := httptest.NewRecorder()
	env.srv.ServeHTTP(upRec, upReq)
	if upRec.Code != http.StatusCreated {
		t.Fatalf("upload expected 201, got %d: %s", upRec.Code, upRec.Body.String())
	}
	var upResp struct {
		Data []struct {
			URL string `json:"url"`
		} `json:"data"`
	}
	_ = json.Unmarshal(upRec.Body.Bytes(), &upResp)
	getUp := env.doJSON(http.MethodGet, upResp.Data[0].URL, "", nil)
	if getUp.Code != http.StatusOK || getUp.Body.String() != "hello attachment" {
		t.Fatalf("public upload preview expected 200 hello attachment, got %d %q", getUp.Code, getUp.Body.String())
	}

	// 3. Report views create + run
	rvCreate := env.doJSON(http.MethodPost, "/api/system/report-views", adminToken, map[string]any{
		"name":       "All Assets",
		"dataSource": "assets",
		"fields":     []string{"id", "name", "status"},
	})
	if rvCreate.Code != http.StatusCreated {
		t.Fatalf("create report view expected 201, got %d: %s", rvCreate.Code, rvCreate.Body.String())
	}
	var rvResp struct {
		Data struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	_ = json.Unmarshal(rvCreate.Body.Bytes(), &rvResp)
	rvRun := env.doJSON(http.MethodGet, "/api/system/report-views/"+rvResp.Data.ID+"/run", adminToken, nil)
	if rvRun.Code != http.StatusOK || !strings.Contains(rvRun.Body.String(), "AST-001") {
		t.Fatalf("run report view expected 200 with AST-001, got %d: %s", rvRun.Code, rvRun.Body.String())
	}

	// 4. Company in-use delete protection (409)
	delInUse := env.doJSON(http.MethodDelete, "/api/system/companies/COMP-001", adminToken, nil)
	if delInUse.Code != http.StatusConflict {
		t.Fatalf("deleting company in use expected 409, got %d: %s", delInUse.Code, delInUse.Body.String())
	}

	// 5. Consumable import & export
	cTpl := env.doJSON(http.MethodGet, "/apps/asset-hub/api/consumables/export/template?lang=en", adminToken, nil)
	if cTpl.Code != http.StatusOK {
		t.Fatalf("consumable template expected 200, got %d", cTpl.Code)
	}
	cf, err := excelize.OpenReader(bytes.NewReader(cTpl.Body.Bytes()))
	if err != nil {
		t.Fatalf("open consumable template: %v", err)
	}
	cSheet := cf.GetSheetName(0)
	cRow := []any{"Blue Pen", "PEN-001", "0.5mm", "HITOSEA", "OfficeSupplies", 50, "pcs", "Admin", "HQ", 10, "", "2.50", "CNY", "Gel pen"}
	for idx, val := range cRow {
		cell, _ := excelize.CoordinatesToCellName(idx+1, 2)
		_ = cf.SetCellValue(cSheet, cell, val)
	}
	var cBuf bytes.Buffer
	_ = cf.Write(&cBuf)
	_ = cf.Close()

	var cImpBody bytes.Buffer
	cmw := multipart.NewWriter(&cImpBody)
	cpart, _ := cmw.CreateFormFile("file", "cons.xlsx")
	_, _ = cpart.Write(cBuf.Bytes())
	_ = cmw.Close()
	cReq := httptest.NewRequest(http.MethodPost, "/api/consumables/import", &cImpBody)
	cReq.Header.Set("Content-Type", cmw.FormDataContentType())
	cReq.Header.Set("Authorization", "Bearer "+adminToken)
	cRec := httptest.NewRecorder()
	env.srv.ServeHTTP(cRec, cReq)
	if cRec.Code != http.StatusOK || !strings.Contains(cRec.Body.String(), `"imported":1`) {
		t.Fatalf("consumable import expected 200 imported=1, got %d: %s", cRec.Code, cRec.Body.String())
	}
}
