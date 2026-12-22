package main

import "testing"

func TestOldSettingsAreRefused(t *testing.T) {
	if err := oldSettings([]string{"PATH=/bin", "VESTA_HOSTS=vesta"}); err != nil {
		t.Error(err)
	}
	if err := oldSettings([]string{"PINO_BACKUP_DIR=/backups"}); err == nil || err.Error() != "PINO_BACKUP_DIR is now called VESTA_BACKUP_DIR: rename the setting" {
		t.Error(err)
	}
}
