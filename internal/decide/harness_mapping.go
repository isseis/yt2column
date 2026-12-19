package decide

import (
	"fmt"
	"strings"

	"github.com/isseis/yt2column/internal/harnessmapping"
	"github.com/isseis/yt2column/internal/modelpattern"
)

// parseHarnessMapping reads the "### Harness model mapping" table of
// origin/main:.claude/commands/_context.md through harnessmapping, which
// validates it fail-closed per _context.md's "Strict grammar" rules. A table
// that cannot be read is reported as errContextDoc followed by the rule it
// broke, without harnessmapping's own prefix, so the line errMsg writes to
// standard error stays what the subcommands wrote before the reading moved.
func parseHarnessMapping(contextDoc []byte) (harnessmapping.Table, error) {
	table, err := harnessmapping.Parse(contextDoc)
	if err != nil {
		reason := strings.TrimPrefix(err.Error(), harnessmapping.ErrMapping.Error()+": ")
		return harnessmapping.Table{}, fmt.Errorf("%w: %s", errContextDoc, reason)
	}
	return table, nil
}

// highAgentPatterns returns the verification patterns of the rows with
// Role == high and Launch == agent (self-verifying harnesses). It fails
// closed when there is none.
func highAgentPatterns(rows []harnessmapping.Row) ([]modelpattern.Pattern, error) {
	var pats []modelpattern.Pattern
	for _, r := range rows {
		if r.Role == harnessmapping.RoleHigh && r.Launch == harnessmapping.LaunchAgent {
			pats = append(pats, modelpattern.New(r.Pattern))
		}
	}
	if len(pats) == 0 {
		return nil, fmt.Errorf("%w: no high-role agent verification pattern in Harness model mapping", errContextDoc)
	}
	return pats, nil
}
