package service

import (
	"context"
	"strconv"
	"strings"

	"github.com/rs/zerolog"

	"github.com/securepatrol/backend/internal/config"
	"github.com/securepatrol/backend/internal/export"
	"github.com/securepatrol/backend/internal/model"
	"github.com/securepatrol/backend/internal/repository"
	"github.com/securepatrol/backend/internal/storage"
)

// MaxLogoBytes limits the upload of a client's logo.
const MaxLogoBytes = 1 << 20

// SiteBrand is the brand a PDF about a site carries: its client's, whoever
// downloads it (D-140). Nil keeps GARDA's plain header: no VENDOR_REALM, no
// client or no brand. A report never fails because of a brand, so what cannot
// be read is logged and left out.
func SiteBrand(ctx context.Context, db repository.DBTX, stg *storage.Client, cfg *config.Config, log zerolog.Logger, site *model.Site) *export.Brand {
	if cfg.VendorRealm == "" || site.ClientOrgID == nil {
		return nil
	}
	client, err := repository.GetClient(ctx, db, *site.ClientOrgID)
	if err != nil {
		log.Warn().Err(err).Str("site_id", site.ID).Msg("report brand not readable")
		return nil
	}
	if !client.Branded() {
		return nil
	}
	b := &export.Brand{Name: client.DisplayName()}
	if client.BrandPrimaryHex != nil {
		if rgb, err := strconv.ParseUint(strings.TrimPrefix(*client.BrandPrimaryHex, "#"), 16, 24); err == nil {
			b.RGB = [3]int{int(rgb >> 16), int(rgb >> 8 & 0xff), int(rgb & 0xff)}
		}
	}
	if client.BrandLogoKey != nil {
		data, ok, err := stg.Get(ctx, cfg.MinioBucketPhotos, *client.BrandLogoKey, MaxLogoBytes)
		if err == nil && ok {
			b.W, b.H, err = export.ImageConfig(data)
		}
		if err != nil || !ok {
			log.Warn().Err(err).Str("key", *client.BrandLogoKey).Msg("report logo not readable")
		} else {
			b.JPEG = data
		}
	}
	return b
}
