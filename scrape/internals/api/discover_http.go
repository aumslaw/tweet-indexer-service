package twitterAPI

import (
	"io"
	"strings"

	http "github.com/bogdanfinn/fhttp"
)

// getPage fetches a page or script. Session cookies are attached only for
// x.com itself (withSession), never for the CDN that serves the bundles.
func (tc *TwitterClient) getPage(u string, withSession bool) ([]byte, int, error) {
	req, err := http.NewRequest(http.MethodGet, u, nil)
	if err != nil {
		return nil, 0, err
	}
	req.Header = http.Header{
		"accept":          {"*/*"},
		"accept-language": {"en-US,en;q=0.9"},
		"user-agent":      {tc.Headers.Get("user-agent")},
	}
	if withSession {
		pairs := make([]string, 0, len(tc.Cookies))
		for _, ck := range tc.Cookies {
			if ck != nil && ck.Name != "" {
				pairs = append(pairs, ck.Name+"="+ck.Value)
			}
		}
		req.Header.Set("cookie", strings.Join(pairs, "; "))
	}
	resp, err := (*tc.Client).Do(req)
	if err != nil {
		return nil, 0, &APIError{Kind: KindTransient, Message: "page request failed"}
	}
	defer resp.Body.Close()
	b, err := io.ReadAll(io.LimitReader(resp.Body, 32<<20))
	return b, resp.StatusCode, err
}
