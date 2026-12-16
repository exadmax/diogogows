package main

import (
	"context"
	"errors"
	"log"
	"os"
	"path/filepath"
	"time"
)

// A manual rollback pauses automatic DOS updates until the administrator applies
// a version again. Never silently reinstall what the administrator just removed.
func (d *deskAPI) dosAutoPausePath() string {
	return filepath.Join(d.assetsRoot("js-dos"), "auto-paused")
}

func (d *deskAPI) pauseDOSAuto() error {
	if err := os.MkdirAll(d.assetsRoot("js-dos"), 0700); err != nil {
		return err
	}
	return os.WriteFile(d.dosAutoPausePath(), nil, 0600)
}

func (d *deskAPI) resumeDOSAuto() error {
	if err := os.Remove(d.dosAutoPausePath()); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}

func dosAutoCandidate(installed string, result updResult) string {
	if result.Err != "" || !updStable.MatchString(result.Latest) ||
		!updStable.MatchString(installed) || semCmp(result.Latest, installed) <= 0 {
		return ""
	}
	return result.Latest
}

func (d *deskAPI) autoApplyDOS(ctx context.Context) {
	if !d.upd.applyMu.TryLock() {
		return
	}
	defer d.upd.applyMu.Unlock()
	if _, err := os.Stat(d.dosAutoPausePath()); !errors.Is(err, os.ErrNotExist) {
		return
	}
	d.upd.mu.Lock()
	result := d.upd.res["js-dos"]
	d.upd.mu.Unlock()
	installed, _ := d.updInstalled(updComp{ID: "js-dos", Manifest: "js-dos"})
	version := dosAutoCandidate(installed, result)
	if version == "" {
		return
	}
	ctx, cancel := context.WithTimeout(ctx, 90*time.Second)
	defer cancel()
	versions, err := d.updApplyAssetsVersion(ctx, "js-dos", version)
	if err != nil {
		log.Printf("desktop: atualização automática DOS: %v", err)
		return
	}
	log.Printf("desktop: atualização automática DOS: %v", versions)
}
