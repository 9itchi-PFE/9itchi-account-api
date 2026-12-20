package services

import (
	"regexp"
	"strings"

	"9itchi-account-api/models/api"
	"9itchi-account-api/models/db"
)

const (
	maxTouchTag      = 32
	maxTouchHost     = 100
	maxTouchLanding  = 120
	touchIDPlacement = ":id"
)

var (
	touchTag     = regexp.MustCompile(`^[a-z0-9_-]{1,32}$`)
	touchHost    = regexp.MustCompile(`^[a-z0-9]([a-z0-9.-]*[a-z0-9])?$`)
	touchLanding = regexp.MustCompile(`^/[A-Za-z0-9/_.:~%-]*$`)
	touchUUID    = regexp.MustCompile(`(?i)[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}`)
)

// CleanFirstTouch keeps only what is safe to store: tags of [a-z0-9_-] (32 at most), a referrer that is a bare
// hostname, a landing path without query or fragment whose ids are folded. Every other value is dropped, the
// rest kept: attribution never makes a sign-up fail. Nil when nothing is left.
func CleanFirstTouch(t *api.FirstTouch) *api.FirstTouch {
	if t == nil {
		return nil
	}
	clean := api.FirstTouch{
		Referrer:    touchValue(t.Referrer, maxTouchHost, touchHost),
		UTMSource:   touchValue(t.UTMSource, maxTouchTag, touchTag),
		UTMMedium:   touchValue(t.UTMMedium, maxTouchTag, touchTag),
		UTMCampaign: touchValue(t.UTMCampaign, maxTouchTag, touchTag),
		Landing:     cleanLanding(t.Landing),
	}
	if clean == (api.FirstTouch{}) {
		return nil
	}
	return &clean
}

func touchValue(v string, max int, shape *regexp.Regexp) string {
	v = strings.ToLower(strings.TrimSpace(v))
	if len(v) > max || !shape.MatchString(v) {
		return ""
	}
	return v
}

func cleanLanding(v string) string {
	v = strings.TrimSpace(v)
	if len(v) > 4*maxTouchLanding {
		return ""
	}
	// A query or a fragment is never kept: it can carry anything.
	if i := strings.IndexAny(v, "?#"); i >= 0 {
		v = v[:i]
	}
	v = touchUUID.ReplaceAllString(v, touchIDPlacement)
	if v == "" || len(v) > maxTouchLanding || !touchLanding.MatchString(v) {
		return ""
	}
	return v
}

// applyFirstTouch sets the user's first touch, cleaned, before the account is created.
func applyFirstTouch(u *db.User, t *api.FirstTouch) {
	t = CleanFirstTouch(t)
	if t == nil {
		return
	}
	u.FirstReferrer, u.FirstUTMSource, u.FirstUTMMedium = nonEmpty(t.Referrer), nonEmpty(t.UTMSource), nonEmpty(t.UTMMedium)
	u.FirstUTMCampaign, u.FirstLanding = nonEmpty(t.UTMCampaign), nonEmpty(t.Landing)
}

func nonEmpty(v string) *string {
	if v == "" {
		return nil
	}
	return &v
}

// firstTouchPayload is the first touch as it travels in user.registered: only the keys that have a value; nil
// when the account has none, so the event stays what it was for an account without a touch.
func firstTouchPayload(u *db.User) map[string]string {
	out := map[string]string{}
	for key, v := range map[string]*string{
		"referrer": u.FirstReferrer, "utm_source": u.FirstUTMSource, "utm_medium": u.FirstUTMMedium,
		"utm_campaign": u.FirstUTMCampaign, "landing": u.FirstLanding,
	} {
		if v != nil {
			out[key] = *v
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}
