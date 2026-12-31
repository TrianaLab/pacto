package runrecord

import (
	"errors"
	"net/url"
)

// CleanRunURL keeps an http or https URL with a host and no userinfo,
// without its query and fragment: the one rule `pacto ci` writes a record's
// ciRunUrl by and every reader serves it by, since a record written straight
// to the stats repository is unsigned. An error never echoes the URL, which
// may hold a secret.
func CleanRunURL(raw string) (string, error) {
	if raw == "" {
		return "", nil
	}
	u, err := url.Parse(raw)
	switch {
	case err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "":
		return "", errors.New("run-url is not an http or https URL with a host; it was left out")
	case u.User != nil:
		return "", errors.New("run-url carries credentials; it was left out")
	}
	u.RawQuery, u.ForceQuery, u.Fragment, u.RawFragment = "", false, "", ""
	return u.String(), nil
}
