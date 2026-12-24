package matcher

import (
	"strings"

	"github.com/chentinghsuan/hop/internal/config"
	"github.com/chentinghsuan/hop/internal/connector"
)

// MatchResult contains the matching targets and classification.
type MatchResult struct {
	ExactSingle *config.ResolvedTarget
	Candidates  []config.ResolvedTarget
}

// SmartMatch takes user-provided command-line arguments (in any order)
// and finds matching targets against EnvKey, ServiceType, and InstanceKey.
func SmartMatch(tokens []string, allTargets []config.ResolvedTarget, reg *connector.Registry) MatchResult {
	if len(tokens) == 0 {
		return MatchResult{
			Candidates: allTargets,
		}
	}

	cleanTokens := make([]string, 0, len(tokens))
	for _, t := range tokens {
		t = strings.TrimSpace(t)
		if t != "" {
			cleanTokens = append(cleanTokens, strings.ToLower(t))
		}
	}

	if len(cleanTokens) == 0 {
		return MatchResult{Candidates: allTargets}
	}

	// 1. Try Strict Match (every token must match a distinct field: env, service, or instance)
	var exactCandidates []config.ResolvedTarget
	for _, target := range allTargets {
		if matchesTargetStrict(cleanTokens, target, reg) {
			targetCopy := target
			exactCandidates = append(exactCandidates, targetCopy)
		}
	}

	if len(exactCandidates) == 1 {
		return MatchResult{
			ExactSingle: &exactCandidates[0],
			Candidates:  exactCandidates,
		}
	}

	if len(exactCandidates) > 1 {
		return MatchResult{
			Candidates: exactCandidates,
		}
	}

	// 2. Fallback: Fuzzy / Substring match across all fields and DisplayName
	var fuzzyCandidates []config.ResolvedTarget
	for _, target := range allTargets {
		if matchesTargetFuzzy(cleanTokens, target) {
			targetCopy := target
			fuzzyCandidates = append(fuzzyCandidates, targetCopy)
		}
	}

	if len(fuzzyCandidates) == 1 {
		return MatchResult{
			ExactSingle: &fuzzyCandidates[0],
			Candidates:  fuzzyCandidates,
		}
	}

	return MatchResult{
		Candidates: fuzzyCandidates,
	}
}

// matchesTargetStrict checks if all tokens can be mapped to distinct target attributes:
// EnvKey, ServiceType (or alias), and InstanceKey.
func matchesTargetStrict(tokens []string, target config.ResolvedTarget, reg *connector.Registry) bool {
	if len(tokens) > 3 {
		return false
	}

	envKey := strings.ToLower(target.EnvKey)
	serviceType := strings.ToLower(target.ServiceType)
	instanceKey := strings.ToLower(target.InstanceKey)

	// Build alias set for the target's service
	serviceAliases := map[string]bool{serviceType: true}
	if reg != nil {
		if conn, ok := reg.Get(serviceType); ok {
			serviceAliases[strings.ToLower(conn.Type())] = true
			for _, a := range conn.Aliases() {
				serviceAliases[strings.ToLower(a)] = true
			}
		}
	}

	// Backtrack across the 3 distinct slots so token order never affects matching
	// when field names or service aliases overlap.
	var match func(idx int, usedEnv, usedService, usedInstance bool) bool
	match = func(idx int, usedEnv, usedService, usedInstance bool) bool {
		if idx == len(tokens) {
			return true
		}

		tok := tokens[idx]
		if !usedEnv && tok == envKey {
			if match(idx+1, true, usedService, usedInstance) {
				return true
			}
		}
		if !usedService && serviceAliases[tok] {
			if match(idx+1, usedEnv, true, usedInstance) {
				return true
			}
		}
		if !usedInstance && tok == instanceKey {
			if match(idx+1, usedEnv, usedService, true) {
				return true
			}
		}
		return false
	}

	return match(0, false, false, false)
}

// matchesTargetFuzzy checks if each token appears as a substring in the target's metadata
func matchesTargetFuzzy(tokens []string, target config.ResolvedTarget) bool {
	searchHaystack := strings.ToLower(strings.Join([]string{
		target.EnvKey,
		target.EnvName,
		target.ServiceType,
		target.InstanceKey,
		target.DisplayName,
	}, " "))

	for _, tok := range tokens {
		if !strings.Contains(searchHaystack, tok) {
			return false
		}
	}
	return true
}
