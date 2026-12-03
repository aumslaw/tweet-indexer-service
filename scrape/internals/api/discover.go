package twitterAPI

import (
	"fmt"
	"net/url"
	"regexp"
	"sort"
	"strings"
)

// Discovered is what the live x.com web bundle says about one GraphQL
// operation. Only names and ids are read; X decides feature values server side.
type Discovered struct {
	Name            string
	QueryID         string
	FeatureSwitches []string
	FieldToggles    []string
	Source          string // bundle file it was found in
}

var (
	scriptSrcRe = regexp.MustCompile(`https://abs\.twimg\.com/[A-Za-z0-9_\-./]+\.js`)
	importRe    = regexp.MustCompile(`["'(](?:\./|/)?((?:assets/)?[A-Za-z0-9_\-.]+\.js)["')]`)
	// {queryId:"abc",operationName:"Following",operationType:"query",metadata:{featureSwitches:[..],fieldToggles:[..]}}
	fullOpRe   = regexp.MustCompile(`queryId:"([A-Za-z0-9_\-]+)",operationName:"([A-Za-z0-9_]+)",operationType:"[a-z]+",metadata:\{featureSwitches:\[([^\]]*)\],fieldToggles:\[([^\]]*)\]`)
	looseOpRe1 = regexp.MustCompile(`queryId:\s*"([A-Za-z0-9_\-]{10,40})"\s*,\s*operationName:\s*"([A-Za-z0-9_]+)"`)
	looseOpRe2 = regexp.MustCompile(`operationName:\s*"([A-Za-z0-9_]+)"[^{}]{0,80}?queryId:\s*"([A-Za-z0-9_\-]{10,40})"`)
	quotedRe   = regexp.MustCompile(`"([A-Za-z0-9_]+)"`)
)

// ScanOperations extracts operation definitions from one JS bundle source.
func ScanOperations(src string) []Discovered {
	var res []Discovered
	for _, m := range fullOpRe.FindAllStringSubmatch(src, -1) {
		res = append(res, Discovered{Name: m[2], QueryID: m[1], FeatureSwitches: quoted(m[3]), FieldToggles: quoted(m[4])})
	}
	if len(res) > 0 {
		return res
	}
	for _, m := range looseOpRe1.FindAllStringSubmatch(src, -1) {
		res = append(res, Discovered{Name: m[2], QueryID: m[1]})
	}
	for _, m := range looseOpRe2.FindAllStringSubmatch(src, -1) {
		res = append(res, Discovered{Name: m[1], QueryID: m[2]})
	}
	return res
}

// Discover loads x.com/home as this session (the logged-in shell carries the
// bundle list) and scans the JS bundles for the wanted operation names. Best
// effort: it depends on how X bundles its code. maxFiles bounds the crawl.
func (tc *TwitterClient) Discover(wanted []string, maxFiles int) (map[string]Discovered, error) {
	if maxFiles <= 0 {
		maxFiles = 400
	}
	want := map[string]bool{}
	for _, w := range wanted {
		want[w] = true
	}
	html, status, err := tc.getPage("https://x.com/home", true)
	if err != nil {
		return nil, err
	}
	if status != 200 {
		return nil, &APIError{Kind: KindSessionDead, Status: status, Message: "x.com/home did not load for this session"}
	}

	queue := uniqSorted(scriptSrcRe.FindAllString(string(html), -1))
	seen := map[string]bool{}
	out := map[string]Discovered{}
	for len(queue) > 0 && len(seen) < maxFiles && len(out) < len(want) {
		u := queue[0]
		queue = queue[1:]
		if seen[u] {
			continue
		}
		seen[u] = true
		js, st, err := tc.getPage(u, false)
		if err != nil || st != 200 {
			continue
		}
		src := string(js)
		for _, d := range ScanOperations(src) {
			if want[d.Name] {
				if _, dup := out[d.Name]; !dup {
					d.Source = u
					out[d.Name] = d
				}
			}
		}
		base, _ := url.Parse(u)
		for _, m := range importRe.FindAllStringSubmatch(src, -1) {
			ref, err := url.Parse(m[1])
			if err != nil || base == nil {
				continue
			}
			abs := base.ResolveReference(ref).String()
			if strings.Contains(m[1], "assets/") {
				root := u[:strings.LastIndex(u, "/")+1]
				if i := strings.Index(root, "/assets/"); i >= 0 {
					root = root[:i+1]
				}
				abs = root + m[1]
			}
			if !seen[abs] {
				queue = append(queue, abs)
			}
		}
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("discover: scanned %d bundle files, found none of %v (bundle format changed?)", len(seen), wanted)
	}
	return out, nil
}

// ApplyDiscovered updates the in-memory operation table: the query id is
// replaced and any feature switch the bundle lists that config lacks is added
// as false (the same fallback the missing-feature retry uses). Returns the
// config keys whose query id changed.
func ApplyDiscovered(found map[string]Discovered) []string {
	opsMu.Lock()
	defer opsMu.Unlock()
	var changed []string
	for key, op := range ops {
		d, ok := found[op.Name]
		if !ok {
			continue
		}
		if op.QueryID != d.QueryID {
			changed = append(changed, key)
			op.QueryID = d.QueryID
		}
		feats := copyFlags(op.Features)
		for _, f := range d.FeatureSwitches {
			if _, present := feats[f]; !present {
				feats[f] = false
			}
		}
		op.Features = feats
		ops[key] = op
	}
	sort.Strings(changed)
	return changed
}

// OperationNames lists the configured operation names (for Discover).
func OperationNames() []string {
	opsMu.RLock()
	defer opsMu.RUnlock()
	var out []string
	for _, o := range ops {
		out = append(out, o.Name)
	}
	sort.Strings(out)
	return out
}

func quoted(s string) []string {
	var out []string
	for _, m := range quotedRe.FindAllStringSubmatch(s, -1) {
		out = append(out, m[1])
	}
	return out
}

func uniqSorted(in []string) []string {
	m := map[string]bool{}
	var out []string
	for _, s := range in {
		if !m[s] {
			m[s] = true
			out = append(out, s)
		}
	}
	sort.Strings(out)
	return out
}
