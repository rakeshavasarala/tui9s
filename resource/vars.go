package resource

// VarProvider is an optional resource hook that supplies plugin variables
// from the current scope and selected row.
type VarProvider interface {
	VarNames() []string
	Vars(s Scope, r *Row) map[string]string
}

// ScopeVars is an optional companion to VarProvider. Names listed here stay
// usable with multi: true because they do not change per row.
type ScopeVars interface {
	ScopeVarNames() []string
}

// RowVarNames returns the provider names that vary per row.
func RowVarNames(p VarProvider) []string {
	if p == nil {
		return nil
	}
	scope := map[string]bool{}
	if s, ok := p.(ScopeVars); ok {
		for _, n := range s.ScopeVarNames() {
			scope[n] = true
		}
	}
	var out []string
	for _, n := range p.VarNames() {
		if !scope[n] {
			out = append(out, n)
		}
	}
	return out
}
