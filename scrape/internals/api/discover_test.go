package twitterAPI

import (
	"testing"

	"github.com/jeetdotso/tweet-indexer-service/config"
)

func TestScanOperationsFullAndLoose(t *testing.T) {
	src := `a={queryId:"gsxNGYhRKA6iYYSInE9qew",operationName:"Following",operationType:"query",metadata:{featureSwitches:["f_one","f_two"],fieldToggles:["t_one"]}};` +
		`b={queryId:"zzzzzzzzzzzzzzzzzz",operationName:"Other",operationType:"query",metadata:{featureSwitches:[],fieldToggles:[]}}`
	got := ScanOperations(src)
	if len(got) != 2 || got[0].Name != "Following" || got[0].QueryID != "gsxNGYhRKA6iYYSInE9qew" || len(got[0].FeatureSwitches) != 2 || got[0].FieldToggles[0] != "t_one" {
		t.Fatalf("full shape: %+v", got)
	}
	loose := ScanOperations(`x={queryId:"abcdefghij1234",operationName:"UserByScreenName"}; y={operationName:"Following",foo:1,queryId:"qrstuvwxyz5678"}`)
	if len(loose) != 2 || loose[0].Name != "UserByScreenName" || loose[1].QueryID != "qrstuvwxyz5678" {
		t.Fatalf("loose shape: %+v", loose)
	}
	if len(ScanOperations("nothing here")) != 0 {
		t.Fatal("expected no matches")
	}
}

func TestApplyDiscoveredUpdatesIDAndAddsMissingFlags(t *testing.T) {
	Configure(config.XConfig{Operations: map[string]config.GraphQLOperation{
		"following": {Name: "Following", QueryID: "old", Features: map[string]bool{"keep": true}},
	}})
	changed := ApplyDiscovered(map[string]Discovered{"Following": {Name: "Following", QueryID: "new", FeatureSwitches: []string{"keep", "added"}}})
	if len(changed) != 1 || changed[0] != "following" {
		t.Fatalf("changed=%v", changed)
	}
	op, err := operation("following")
	if err != nil || op.QueryID != "new" || op.Features["keep"] != true || op.Features["added"] != false {
		t.Fatalf("op=%+v err=%v", op, err)
	}
	if _, ok := op.Features["added"]; !ok {
		t.Fatal("new flag not added")
	}
}
