package bridge

// Tests for the WebDAV side: the bundle the phone writes is the same file the
// desktop reads (internal/backup), and the saved secrets follow the rules the
// page relies on.

import (
	"context"
	"encoding/json"
	"os"
	"testing"

	"github.com/oboo/moho/internal/backup"
	"github.com/oboo/moho/internal/provider"
	"github.com/oboo/moho/internal/settings"
)

// TestRealBackupDecode decodes a real .bowel file (for example one the desktop
// wrote) with the phone's code, proving the two ends share the format. Skipped
// unless BOWEL_BUNDLE names a file.
func TestRealBackupDecode(t *testing.T) {
	p := os.Getenv("BOWEL_BUNDLE")
	if p == "" {
		t.Skip("set BOWEL_BUNDLE to a .bowel file to decode")
	}
	data, err := os.ReadFile(p)
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	b, err := backup.Decode(data, "")
	if err != nil {
		t.Fatalf("Decode: %v", err)
	}
	if _, err := settings.Decode(b.Settings); err != nil {
		t.Fatalf("settings: %v", err)
	}
	var provs []provider.Provider
	if len(b.Providers) > 0 {
		if err := json.Unmarshal(b.Providers, &provs); err != nil {
			t.Fatalf("providers: %v", err)
		}
	}
	t.Logf("decoded: %d providers, %d provider files, %d rule set files", len(provs), len(b.ProviderFiles), len(b.RuleSetFiles))
}

func TestWebdavBundleRoundtrip(t *testing.T) {
	x := testBridge(t)
	b, err := x.configBundle()
	if err != nil {
		t.Fatalf("configBundle: %v", err)
	}
	data, err := backup.Encode(b, "pw")
	if err != nil {
		t.Fatalf("Encode: %v", err)
	}
	if _, err := backup.Decode(data, ""); err == nil {
		t.Fatal("a sealed file opened without its password")
	}
	got, err := backup.Decode(data, "pw")
	if err != nil {
		t.Fatalf("Decode: %v", err)
	}
	if _, err := settings.Decode(got.Settings); err != nil {
		t.Fatalf("settings from the bundle: %v", err)
	}
	if len(got.Providers) > 0 {
		var provs []provider.Provider
		if err := json.Unmarshal(got.Providers, &provs); err != nil {
			t.Fatalf("providers from the bundle: %v", err)
		}
	}
}

// TestExportBundleFile: an export is written where the save dialog can take
// it, sealed, and reads back with the phone's own decoder.
func TestExportBundleFile(t *testing.T) {
	x := testBridge(t)
	p, n, err := x.exportBundle("pw")
	if err != nil {
		t.Fatalf("exportBundle: %v", err)
	}
	data, err := os.ReadFile(p)
	if err != nil {
		t.Fatalf("read export: %v", err)
	}
	if len(data) != n {
		t.Fatalf("size %d, file %d", n, len(data))
	}
	if _, err := backup.Decode(data, ""); err == nil {
		t.Fatal("a sealed export opened without its password")
	}
	if _, err := backup.Decode(data, "pw"); err != nil {
		t.Fatalf("decode export: %v", err)
	}
	if err := x.importBundleFile(context.Background(), "", "", "compatible"); err == nil {
		t.Fatal("an empty path was imported")
	}
}

func TestWebdavSaveClear(t *testing.T) {
	x := testBridge(t)
	if err := x.saveWebdav(webdavSettings{URL: "https://dav.example.com/d", User: "u", Password: "p", BackupPassword: "bp", Dir: "bowel"}); err != nil {
		t.Fatalf("save: %v", err)
	}
	c := x.readWebdav()
	if c.Password != "p" || c.BackupPassword != "bp" {
		t.Fatalf("saved = %+v", c)
	}
	// Editing another field with blank secrets keeps the saved ones.
	if err := x.saveWebdav(webdavSettings{URL: "https://dav.example.com/d", User: "u", Dir: "other"}); err != nil {
		t.Fatalf("save again: %v", err)
	}
	c = x.readWebdav()
	if c.Password != "p" || c.BackupPassword != "bp" || c.Dir != "other" {
		t.Fatalf("kept = %+v", c)
	}
	// Clearing the backup-file password drops only it.
	if err := x.saveWebdav(webdavSettings{URL: "https://dav.example.com/d", User: "u", Dir: "bowel", ClearBackupPassword: true}); err != nil {
		t.Fatalf("clear: %v", err)
	}
	c = x.readWebdav()
	if c.BackupPassword != "" || c.Password != "p" {
		t.Fatalf("cleared = %+v", c)
	}
}
