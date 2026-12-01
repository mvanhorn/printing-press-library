package vista

import (
	"fmt"
	"net"
	"net/url"
	"strings"
)

// ValidateThumbnailInput enforces the request's explicit thumbnail choice.
// It does not fetch the asset or infer its image MIME, dimensions, size, video
// duration or target network. Those facts cannot be established from a URL.
//
// Vendor contract: mediaUpdate.thumbnail_url must be the image URL returned by
// findMedia (media search), not an arbitrary external asset. No hostname alone
// establishes that provenance, so the CLI does not invent a domain allowlist.
// See Vista Social's thumbnail guide: video processing must be enabled; match
// the video's aspect ratio; YouTube images must be smaller than2MB. YouTube
// Shorts cannot use custom thumbnails. The request schema does not expose
// enough media/network metadata to enforce those last conditions locally.
func ValidateThumbnailInput(op Operation, input map[string]any) error {
	urlField, offsetField := "", ""
	switch op.OperationID {
	case "mediaCreate", "mediaUpdate":
		urlField, offsetField = "thumbnail_url", "thumb_offset"
	case "postsSave":
		urlField, offsetField = "thumbnail_media_url", "thumbnail_media_offset"
	default:
		return nil
	}
	image, hasImage := input[urlField]
	offset, hasOffset := input[offsetField]
	if !hasImage && !hasOffset {
		return nil
	}
	if hasImage && hasOffset {
		return fmt.Errorf("input: choose %s or %s, not both", urlField, offsetField)
	}
	if op.OperationID == "mediaCreate" && input["type"] != "video" {
		return fmt.Errorf("input.type must be video when %s or %s is supplied", urlField, offsetField)
	}
	if hasImage {
		s, ok := image.(string)
		if !ok {
			return fmt.Errorf("input.%s must be an image URL string", urlField)
		}
		if err := validatePublicThumbnailURL(s); err != nil {
			return fmt.Errorf("input.%s: %w", urlField, err)
		}
	}
	if hasOffset {
		n, ok := numberValue(offset)
		if !ok {
			return fmt.Errorf("input.%s must be a number of seconds", offsetField)
		}
		if n.Sign() < 0 {
			return fmt.Errorf("input.%s must be zero or a positive number of seconds", offsetField)
		}
	}
	if op.OperationID == "postsSave" {
		if customization, ok := input["customization"].(map[string]any); ok {
			if processing, specified := customization["video_processing"]; specified && processing == false {
				return fmt.Errorf("input.customization.video_processing must be true to customize a video thumbnail; remove the false override or explicitly enable video processing")
			}
		}
	}
	return nil
}

func validatePublicThumbnailURL(raw string) error {
	if strings.TrimSpace(raw) != raw || raw == "" {
		return fmt.Errorf("provide a public HTTP(S) image URL; a local file path cannot be fetched by Vista Social")
	}
	u, err := url.Parse(raw)
	if err != nil || u.Opaque != "" || (u.Scheme != "https" && u.Scheme != "http") || u.Hostname() == "" || u.User != nil {
		return fmt.Errorf("provide a public HTTP(S) image URL without embedded credentials; file:// and local paths cannot be fetched by Vista Social")
	}
	host := strings.TrimSuffix(strings.ToLower(u.Hostname()), ".")
	if host == "localhost" || strings.HasSuffix(host, ".localhost") || strings.HasSuffix(host, ".local") {
		return fmt.Errorf("thumbnail URL must be public; a local hostname cannot be fetched by Vista Social")
	}
	if ip := net.ParseIP(host); ip != nil && (ip.IsLoopback() || ip.IsPrivate() || ip.IsUnspecified() || ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() || ip.IsMulticast()) {
		return fmt.Errorf("thumbnail URL must be public; a private or local IP address cannot be fetched by Vista Social")
	}
	return nil
}
