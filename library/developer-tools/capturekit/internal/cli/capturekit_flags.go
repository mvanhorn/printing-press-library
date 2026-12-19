// Copyright 2026 Josselin and contributors. Licensed under Apache-2.0. See LICENSE.

package cli

// The capture option flags shared by shot, diff and matrix.

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/spf13/cobra"
)

var (
	captureFormats = []string{"png", "jpeg", "jpg", "webp", "pdf"}
	captureDevices = []string{"galaxy_fold4", "galaxy_s23", "galaxy_s23_ultra", "galaxy_s8", "huawei_mate_50_pro",
		"huawei_p60_pro", "ipad", "iphone_12", "iphone_13_mini", "iphone_13_pro_max", "iphone_14_pro",
		"iphone_14_pro_max", "iphone_x", "pixel_5", "pixel_6a", "pixel_7_pro", "redmi_note_11", "redmi_note_12_pro"}
	waitUntilValues = []string{"domcontentloaded", "load", "networkidle0", "networkidle2"}
)

// normalizeDevice accepts "iPhone 14 Pro", "iphone-14-pro" or "iphone_14_pro".
func normalizeDevice(v string) (string, error) {
	d := strings.ToLower(strings.TrimSpace(v))
	d = strings.NewReplacer(" ", "_", "-", "_").Replace(d)
	for _, ok := range captureDevices {
		if d == ok {
			return d, nil
		}
	}
	return "", usageErr(fmt.Errorf("unknown device %q: use one of %s", v, strings.Join(captureDevices, ", ")))
}

// parseViewport reads "1280x800".
func parseViewport(v string) (w, h int, err error) {
	a, b, ok := strings.Cut(strings.ToLower(strings.TrimSpace(v)), "x")
	if ok {
		w, err = strconv.Atoi(strings.TrimSpace(a))
		if err == nil {
			h, err = strconv.Atoi(strings.TrimSpace(b))
		}
	}
	if !ok || err != nil || w < 100 || h < 100 || w > 10000 || h > 20000 {
		return 0, 0, usageErr(fmt.Errorf("invalid viewport %q: use WIDTHxHEIGHT such as 1280x800", v))
	}
	return w, h, nil
}

type captureFlagSet struct {
	format, device, viewport, selector, waitUntil, waitForSelector string
	fullPage, removeCookieBanners, removeAds                       bool
	delay, scaleFactor                                             float64
	imageQuality                                                   int
	withDevice                                                     bool
}

// addCaptureFlags registers the shared capture flags; withDevice adds
// --device and --viewport (matrix has its own list flags instead).
func addCaptureFlags(cmd *cobra.Command, s *captureFlagSet, withDevice bool) {
	s.withDevice = withDevice
	f := cmd.Flags()
	f.StringVar(&s.format, "format", "", "Output format: png (default), jpeg, webp or pdf")
	if withDevice {
		f.StringVar(&s.device, "device", "", "Device preset to emulate, e.g. iphone_14_pro, ipad, pixel_7_pro")
		f.StringVar(&s.viewport, "viewport", "", "Browser viewport as WIDTHxHEIGHT, e.g. 1440x900 (default 1280x1024)")
	}
	f.BoolVar(&s.fullPage, "full-page", false, "Capture the whole page instead of the visible viewport")
	f.StringVar(&s.selector, "selector", "", "CSS selector of one element to capture")
	f.BoolVar(&s.removeCookieBanners, "remove-cookie-banners", false, "Remove cookie banners before capture")
	f.BoolVar(&s.removeAds, "remove-ads", false, "Remove ads before capture")
	f.Float64Var(&s.delay, "delay", 0, "Seconds to wait after load before capture (0 to 10)")
	f.StringVar(&s.waitUntil, "wait-until", "", "Page event to wait for: domcontentloaded, load, networkidle0 or networkidle2")
	f.StringVar(&s.waitForSelector, "wait-for-selector", "", "CSS selector to wait for before capture")
	f.Float64Var(&s.scaleFactor, "scale-factor", 0, "Device scale factor for high-resolution captures, e.g. 2")
	f.IntVar(&s.imageQuality, "image-quality", 0, "Image quality 1-100 for jpeg and webp")
}

// changed reports whether any capture option flag was set.
func (s *captureFlagSet) changed(cmd *cobra.Command) bool {
	for _, n := range []string{"format", "device", "viewport", "full-page", "selector", "remove-cookie-banners", "remove-ads",
		"delay", "wait-until", "wait-for-selector", "scale-factor", "image-quality"} {
		if f := cmd.Flags().Lookup(n); f != nil && f.Changed {
			return true
		}
	}
	return false
}

// params builds the API params for pageURL from the flags that were set.
func (s *captureFlagSet) params(cmd *cobra.Command, pageURL string) (map[string]string, error) {
	p := map[string]string{"url": pageURL}
	ch := func(n string) bool { f := cmd.Flags().Lookup(n); return f != nil && f.Changed }
	if ch("format") {
		v := strings.ToLower(strings.TrimSpace(s.format))
		valid := false
		for _, f := range captureFormats {
			valid = valid || v == f
		}
		if !valid {
			return nil, usageErr(fmt.Errorf("invalid --format %q: use png, jpeg, webp or pdf", s.format))
		}
		p["format"] = v
	}
	if s.withDevice && ch("device") {
		d, err := normalizeDevice(s.device)
		if err != nil {
			return nil, err
		}
		p["device"] = d
	}
	if s.withDevice && ch("viewport") {
		w, h, err := parseViewport(s.viewport)
		if err != nil {
			return nil, err
		}
		p["viewport_width"], p["viewport_height"] = strconv.Itoa(w), strconv.Itoa(h)
	}
	if ch("full-page") {
		p["full_page"] = strconv.FormatBool(s.fullPage)
	}
	if ch("selector") && strings.TrimSpace(s.selector) != "" {
		p["selector"] = strings.TrimSpace(s.selector)
	}
	if ch("remove-cookie-banners") {
		p["remove_cookie_banners"] = strconv.FormatBool(s.removeCookieBanners)
	}
	if ch("remove-ads") {
		p["remove_ads"] = strconv.FormatBool(s.removeAds)
	}
	if ch("delay") {
		if s.delay < 0 || s.delay > 10 {
			return nil, usageErr(fmt.Errorf("--delay must be between 0 and 10 seconds"))
		}
		p["delay"] = strconv.FormatFloat(s.delay, 'f', -1, 64)
	}
	if ch("wait-until") {
		v := strings.ToLower(strings.TrimSpace(s.waitUntil))
		valid := false
		for _, w := range waitUntilValues {
			valid = valid || v == w
		}
		if !valid {
			return nil, usageErr(fmt.Errorf("invalid --wait-until %q: use %s", s.waitUntil, strings.Join(waitUntilValues, ", ")))
		}
		p["wait_until"] = v
	}
	if ch("wait-for-selector") && strings.TrimSpace(s.waitForSelector) != "" {
		p["wait_for_selector"] = strings.TrimSpace(s.waitForSelector)
	}
	if ch("scale-factor") {
		if s.scaleFactor <= 0 || s.scaleFactor > 5 {
			return nil, usageErr(fmt.Errorf("--scale-factor must be above 0 and at most 5"))
		}
		p["scale_factor"] = strconv.FormatFloat(s.scaleFactor, 'f', -1, 64)
	}
	if ch("image-quality") {
		if s.imageQuality < 1 || s.imageQuality > 100 {
			return nil, usageErr(fmt.Errorf("--image-quality must be between 1 and 100"))
		}
		p["image_quality"] = strconv.Itoa(s.imageQuality)
	}
	return p, nil
}

// optionsToParams turns stored canonical options back into API params.
// proxy_id is local identity, not an API param: it is left out, since the
// proxy it stands for is never stored and cannot be sent again from it.
func optionsToParams(pageURL string, opts map[string]string) map[string]string {
	p := map[string]string{"url": pageURL}
	for k, v := range opts {
		if k == proxyIDKey {
			continue
		}
		p[k] = v
	}
	return p
}

// singleURLArg returns the one page URL a command takes as its argument.
func singleURLArg(cmd *cobra.Command, args []string, name string) (string, error) {
	if len(args) != 1 || strings.TrimSpace(args[0]) == "" {
		_ = cmd.Usage()
		return "", usageErr(fmt.Errorf("%s takes exactly one page URL, such as https://capturekit.dev", name))
	}
	return validTargetURL(args[0])
}
