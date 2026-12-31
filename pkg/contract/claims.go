package contract

import (
	"fmt"
	"io/fs"
)

// Claim is what one configuration asks of the block its ref names: the
// values it sets once, and per environment the values that environment's
// file gives it (DM-13, the one claim shape).
type Claim struct {
	Configuration, Ref string
	Values             map[string]any
	Environments       map[string]map[string]any
	Env                map[string]string // the configuration's env: the name the workload reads each connection key as
}

// ClaimsOf is every claim of c, read from fsys: each configuration that
// names a ref, with its values and, per declared environment, the values
// that environment's file gives the configuration. A values file that does
// not read, or that gives a configuration values that are no object, is an
// error: no claim is told from it. It is the one reader of claims.
func ClaimsOf(c *Contract, fsys fs.FS) ([]Claim, error) {
	files := make(map[string]map[string]any, len(c.Environments))
	for _, e := range c.Environments {
		_, values, err := ReadEnvironmentValues(fsys, e)
		if err != nil {
			return nil, fmt.Errorf("cannot read the values of environment %s: %w", e.Name, err)
		}
		files[e.Name] = values
	}
	var out []Claim
	for _, cfg := range c.Configurations {
		if cfg.Ref == "" {
			continue
		}
		claim := Claim{Configuration: cfg.Name, Ref: cfg.Ref, Values: cfg.Values, Environments: map[string]map[string]any{}, Env: cfg.Env}
		for _, e := range c.Environments {
			given := files[e.Name][cfg.Name]
			if given == nil {
				continue
			}
			values, ok := given.(map[string]any)
			if !ok {
				return nil, fmt.Errorf("the values of configuration %s in %s are not an object", cfg.Name, e.Name)
			}
			claim.Environments[e.Name] = values
		}
		out = append(out, claim)
	}
	return out, nil
}
