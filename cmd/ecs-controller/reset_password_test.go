package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/clawpai/CDT-ecs/internal/store"
)

func TestResetPasswordCLIUsesStdinWithoutPrintingSecret(t *testing.T) {
	dir := t.TempDir()
	st, err := store.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	st.SetAdminPassword("old-password")
	st.Close()
	var out bytes.Buffer
	if err = resetPassword(dir, strings.NewReader("new-secret-password\n"), &out); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(out.String(), "new-secret-password") {
		t.Fatal("CLI printed secret")
	}
	st, err = store.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	if !st.CheckAdminPassword("new-secret-password") {
		t.Fatal("CLI did not persist password")
	}
	for _, input := range []string{"short", "   short   \n", "      \n", strings.Repeat("x", 73), "first-password\nsecond-password\n"} {
		if err = resetPassword(dir, strings.NewReader(input), &out); err == nil {
			t.Fatalf("invalid stdin %q accepted", input)
		}
	}
	if err = resetPassword(t.TempDir(), strings.NewReader("new-password"), &out); err == nil {
		t.Fatal("reset initialized absent database")
	}
}

func TestResetPasswordCLITrimsWhitespaceMatchingHTTPLogin(t *testing.T) {
	dir := t.TempDir()
	st, err := store.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	if err := st.SetAdminPassword("initial-pass"); err != nil {
		t.Fatal(err)
	}
	st.Close()

	var out bytes.Buffer
	if err := resetPassword(dir, strings.NewReader("  trimmed-secret-123  \r\n"), &out); err != nil {
		t.Fatalf("resetPassword with surrounding spaces failed: %v", err)
	}
	st, err = store.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	if !st.CheckAdminPassword("trimmed-secret-123") {
		t.Fatal("resetPassword did not trim surrounding whitespace to match HTTP login")
	}
	if st.CheckAdminPassword("  trimmed-secret-123  ") {
		t.Fatal("untrimmed whitespace password should not match")
	}
}

func TestResetPasswordCLIRootPreservesNonRootSQLiteOwnership(t *testing.T) {
	dir := t.TempDir()
	st, err := store.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	if err := st.SetAdminPassword("initial-pass"); err != nil {
		t.Fatal(err)
	}
	st.Close()

	origEUID := currentEUID
	origLchown := lchownPath
	defer func() {
		currentEUID = origEUID
		lchownPath = origLchown
	}()

	// Simulate running as root (UID 0) against a DB owned by the current non-root test user.
	currentEUID = func() int { return 0 }
	chowned := map[string]bool{}
	lchownPath = func(path string, uid, gid int) error {
		chowned[filepath.Base(path)] = true
		return nil
	}

	// Only assert root fixup when test itself runs as non-root (normal macOS/CI dev env).
	dbInfo, err := os.Stat(filepath.Join(dir, "data.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	_, _, expectFixup := dbOwnerForRootFixup(dbInfo)

	var out bytes.Buffer
	if err := resetPassword(dir, strings.NewReader("root-exec-pass-123\n"), &out); err != nil {
		t.Fatalf("resetPassword failed: %v", err)
	}
	if expectFixup {
		if !chowned["data.sqlite"] || !chowned[".secret_encryption.key"] {
			t.Fatalf("expected root fixup to lchown data.sqlite and key, got %+v", chowned)
		}
		if !strings.Contains(out.String(), "属主") {
			t.Fatalf("expected root ownership notice in output, got %q", out.String())
		}
		// Directly verify -wal and -shm files present alongside an active server connection
		// are chowned too, while a symlinked journal trap is NEVER chowned.
		if err := os.WriteFile(filepath.Join(dir, "data.sqlite-wal"), []byte("wal"), 0600); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "data.sqlite-shm"), []byte("shm"), 0600); err != nil {
			t.Fatal(err)
		}
		outside := filepath.Join(t.TempDir(), "outside")
		if err := os.WriteFile(outside, []byte("x"), 0600); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(outside, filepath.Join(dir, "data.sqlite-journal")); err != nil {
			t.Fatal(err)
		}
		chowned = map[string]bool{}
		if err := restoreSQLiteOwnership(dir, 10001, 10001); err != nil {
			t.Fatalf("restoreSQLiteOwnership failed: %v", err)
		}
		if !chowned["data.sqlite-wal"] || !chowned["data.sqlite-shm"] || chowned["data.sqlite-journal"] {
			t.Fatalf("expected -wal and -shm chowned (and symlink journal skipped), got %+v", chowned)
		}
	}
}
