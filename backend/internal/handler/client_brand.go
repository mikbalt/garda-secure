package handler

import (
	"crypto/sha256"
	"encoding/hex"
	"regexp"
	"strings"

	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"

	"github.com/securepatrol/backend/internal/export"
	"github.com/securepatrol/backend/internal/middleware"
	"github.com/securepatrol/backend/internal/model"
	"github.com/securepatrol/backend/internal/repository"
	"github.com/securepatrol/backend/internal/service"
)

// The brand of a client company (TAQ-26, D-140).

const (
	maxBrandName = 80
	logoMaxPx    = 512
)

var hexColor = regexp.MustCompile(`^#[0-9A-Fa-f]{6}$`)

// brandingEnabled: an install without VENDOR_REALM has no client companies to brand.
func (h *Handler) brandingEnabled() bool { return h.Cfg.VendorRealm != "" }

// siteBrand is the header brand of a PDF about the site, nil for none.
func (h *Handler) siteBrand(c *fiber.Ctx, site *model.Site) *export.Brand {
	return service.SiteBrand(c.Context(), h.DB, h.Storage, h.Cfg, h.Log, site)
}

// withLogoURL adds the pre-signed link of the logo.
func (h *Handler) withLogoURL(c *fiber.Ctx, client *model.ClientOrg) {
	if client.BrandLogoKey != nil {
		client.BrandLogoURL, _ = h.Storage.PresignGet(c.Context(), h.Cfg.MinioBucketPhotos, *client.BrandLogoKey, presignTTL)
	}
}

// PUT /clients/:id/brand (multipart: brand_name, brand_primary_hex, logo?,
// remove_logo?) replaces the brand: an empty text clears its field. Without
// logo and remove_logo the logo stays.
func (h *Handler) putClientBrand(c *fiber.Ctx) error {
	if _, err := h.vendorAdmin(c); err != nil {
		return h.fail(c, err)
	}
	ctx := c.Context()
	client, err := repository.GetClient(ctx, h.DB, c.Params("id"))
	if err != nil {
		return h.fail(c, err)
	}
	middleware.SetAuditBefore(c, client)
	// A JSON body would otherwise read as "clear everything".
	form, err := c.MultipartForm()
	if err != nil {
		return h.fail(c, service.BadRequest("invalid_body", "a multipart form is required"))
	}
	name, color := strings.TrimSpace(c.FormValue("brand_name")), strings.TrimSpace(c.FormValue("brand_primary_hex"))
	if err := service.CheckLengths(service.S("brand_name", name, maxBrandName)); err != nil {
		return h.fail(c, err)
	}
	if color != "" && !hexColor.MatchString(color) {
		return h.fail(c, service.BadRequest("invalid_brand_color", "brand_primary_hex must look like #1A2B3C").WithField("brand_primary_hex"))
	}
	oldKey := client.BrandLogoKey
	setLogo, key := c.FormValue("remove_logo") == "true", (*string)(nil)
	if files := form.File["logo"]; len(files) > 0 {
		data, _, err := formImage(files[0], service.MaxLogoBytes)
		if err != nil {
			return h.fail(c, err)
		}
		// One JPEG serves the web and the PDFs; re-encoding drops the metadata.
		jpeg, _, _, err := export.PrepareImage(data, logoMaxPx)
		if err != nil {
			return h.fail(c, service.BadRequest("invalid_image", "the image could not be read or is too large"))
		}
		k, sum := "clients/"+client.ID+"/logo/"+uuid.NewString()+".jpg", sha256.Sum256(jpeg)
		if err := h.Storage.PutNew(ctx, h.Cfg.MinioBucketPhotos, k, jpeg, "image/jpeg", hex.EncodeToString(sum[:])); err != nil {
			return h.fail(c, err)
		}
		setLogo, key = true, &k
	}
	if client, err = repository.SetClientBrand(ctx, h.DB, client.ID, name, color, setLogo, key); err != nil {
		return h.fail(c, err)
	}
	if setLogo && oldKey != nil {
		if err := h.Storage.RemoveAllVersions(ctx, h.Cfg.MinioBucketPhotos, *oldKey); err != nil {
			// The client no longer names it; an orphaned image is harmless.
			h.Log.Warn().Err(err).Str("key", *oldKey).Msg("old client logo not deleted")
		}
	}
	h.withLogoURL(c, client)
	return c.JSON(client)
}

// callerBrand is the brand a client user sees in the web app: that of the one
// client all their visible sites belong to. The client_org claim is not used,
// users of a client's own realm have none. Staff always see GARDA (nil).
func (h *Handler) callerBrand(c *fiber.Ctx) (fiber.Map, error) {
	if !h.brandingEnabled() || !clientView(c) {
		return nil, nil
	}
	sites, err := h.visibleSites(c, false)
	if err != nil || len(sites) == 0 || sites[0].ClientOrgID == nil {
		return nil, err
	}
	for _, s := range sites {
		if s.ClientOrgID == nil || *s.ClientOrgID != *sites[0].ClientOrgID {
			return nil, nil
		}
	}
	client, err := repository.GetClient(c.Context(), h.DB, *sites[0].ClientOrgID)
	if err != nil || !client.Branded() {
		return nil, err
	}
	h.withLogoURL(c, client)
	return fiber.Map{"name": client.DisplayName(), "primary_hex": client.BrandPrimaryHex, "logo_url": client.BrandLogoURL}, nil
}
