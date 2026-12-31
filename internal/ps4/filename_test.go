// SPDX-License-Identifier: GPL-2.0-only
package ps4

import (
	"slices"
	"testing"
)

func TestParseFilenameRealFeedSamples(t *testing.T) {
	t.Run("GoW backport 5.05", func(t *testing.T) {
		m := ParseFilename("folder-3mbrrxm", "God of War Sons of Sparta/UP9000-CUSA57767_00-SONSOFSPARTAPS40-A0101-V0100 5.05.pkg", "update")
		if !m.Backport || m.FirmwareTarget != "5.05" || m.AppVersion != "01.01" || m.BaseVersion != "01.00" {
			t.Fatalf("unexpected meta: %+v", m)
		}
	})
	t.Run("GoW FW range", func(t *testing.T) {
		m := ParseFilename("folder-3mbrrxm", "God of War Sons of Sparta/UP9000-CUSA57767_00-SONSOFSPARTAPS40-A0101-V0100-7.00-12.50.pkg", "update")
		if m.FirmwareTarget != "7.00-12.50" || m.AppVersion != "01.01" || m.BaseVersion != "01.00" {
			t.Fatalf("unexpected meta: %+v", m)
		}
	})
	t.Run("BioShock Fix Game Info", func(t *testing.T) {
		m := ParseFilename("games", "BioShock 1 Legacy Edition/BioShock_ Legacy Edition (CUSA13049) - 1.02 Fix Game Info.pkg", "update")
		if !m.Fix || m.Kind != "Fix Game Info" || m.ParsedVersion != "1.02" || m.Label != "Fix Game Info" {
			t.Fatalf("unexpected meta: %+v", m)
		}
	})
	t.Run("BioShock Rus Txt Voice", func(t *testing.T) {
		m := ParseFilename("games", "BioShock 1 Legacy Edition/BioShock_ Legacy Edition (CUSA13049) - 1.02 Rus_Txt_Voice.pkg", "update")
		if !slices.Contains(m.Languages, "RUS") || m.ContentScope != "Text + Voice" || m.Kind != "Language Pack" {
			t.Fatalf("unexpected meta: %+v", m)
		}
	})
	t.Run("Kena RUS Voice", func(t *testing.T) {
		m := ParseFilename("games", "Kena Bridge of Spirits EUR/Kena_ Bridge of Spirits (CUSA25000) - 2.08 RUS Voice.pkg", "update")
		if !slices.Contains(m.Languages, "RUS") || m.ContentScope != "Voice" || m.ParsedVersion != "2.08" {
			t.Fatalf("unexpected meta: %+v", m)
		}
	})
	t.Run("RDR2 Backport dir and hyphen FW", func(t *testing.T) {
		m := ParseFilename("folder-3mbrrxm", "RDR2_RUS/Backport/RDR2-CUSA085190-v132_PS4-backport-5-05.pkg", "update")
		if !m.Backport || m.FirmwareTarget != "5.05" || m.ParsedVersion != "1.32" {
			t.Fatalf("unexpected meta: %+v", m)
		}
	})
	t.Run("AC Mirage Update.Fix CyB1K", func(t *testing.T) {
		m := ParseFilename("games", "Assassins.Creed.Mirage.v1.02.PS4-CUSA33151/Update.Fix/EP0001-CUSA33151_00-GAME000000000000-A0102-V0100-TheWorldismine-CyB1K.pkg", "update")
		if !m.Fix || m.ReleaseGroup != "CyB1K" || m.AppVersion != "01.02" || m.BaseVersion != "01.00" {
			t.Fatalf("unexpected meta: %+v", m)
		}
	})
	t.Run("Uncharted 4 group from folder", func(t *testing.T) {
		m := ParseFilename("games", "Uncharted 4 v1.32 by MorpheusGames/EP9000-CUSA04529_00-UNCHARTED4000000-A0132-V0100.pkg", "update")
		if m.ReleaseGroup != "MorpheusGames" || m.AppVersion != "01.32" {
			t.Fatalf("unexpected meta: %+v", m)
		}
	})
	t.Run("RDR2 Preorder DLC FXD", func(t *testing.T) {
		m := ParseFilename("folder-3mbrrxm", "RDR2_RUS/DLC/CUSA08519_RED_DEAD_REDEMPTION_2_PREORDER_BONUS_DLC_FXD.pkg", "dlc")
		if !m.FXD || !m.PreOrder || m.Kind != "Pre-Order DLC" {
			t.Fatalf("unexpected meta: %+v", m)
		}
	})
	t.Run("Kena DLC label", func(t *testing.T) {
		m := ParseFilename("games", "Kena Bridge of Spirits EUR/Kena_ Bridge of Spirits (CUSA25000) Celebration Hats for Rot.pkg", "dlc")
		if m.Label != "Celebration Hats for Rot" || m.Kind != "DLC" {
			t.Fatalf("unexpected meta: %+v", m)
		}
	})
	t.Run("Subnautica bracket lang and repack", func(t *testing.T) {
		m := ParseFilename("folder-3mbrrxm", "Subnautica 2 Below Zero Repack [FR_122].pkg", "game")
		if !m.Repack || !slices.Contains(m.Languages, "FR") {
			t.Fatalf("unexpected meta: %+v", m)
		}
	})
}
