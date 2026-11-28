package gate

import (
	"errors"
	"regexp"

	"github.com/TheBeeMaster/OAF/packages/engine/config"
	"github.com/TheBeeMaster/OAF/packages/engine/types"
)

// Evidence is carried in the pull request body as a fenced block:
//
//	```oaf-evidence
//	schemaVersion: "0.1.0"
//	...
//	```
var evidenceRE = regexp.MustCompile("(?s)```oaf-evidence[ \t]*\r?\n(.*?)\r?\n```")

// ErrMultipleEvidence is returned when more than one evidence block exists.
var ErrMultipleEvidence = errors.New("multiple oaf-evidence blocks; exactly one is permitted")

// ExtractEvidence parses the evidence block in a PR body. It returns
// (nil, nil) when there is no block, and an error when a block is present
// but invalid. The result is an untrusted claim.
func ExtractEvidence(body string) (*types.Evidence, error) {
	m := evidenceRE.FindAllStringSubmatch(body, -1)
	if len(m) == 0 {
		return nil, nil
	}
	if len(m) > 1 {
		return nil, ErrMultipleEvidence
	}
	var ev types.Evidence
	if err := config.Decode(config.KindEvidence, "pull request evidence", []byte(m[0][1]), &ev); err != nil {
		return nil, err
	}
	return &ev, nil
}
