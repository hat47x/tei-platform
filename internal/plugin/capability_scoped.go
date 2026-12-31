package plugin

import "tei/internal/environment"

// The Scoped names are the ones the product entrances call. There is one
// resolver, so each is the plain function under its older name.

// ResolveEnvironmentScoped is ResolveEnvironment.
func (c Catalog) ResolveEnvironmentScoped(env environment.Environment) (ResolvedSet, error) {
	return c.ResolveEnvironment(env)
}

// BuildLockScoped is BuildLock.
func (c Catalog) BuildLockScoped(envs []environment.Environment) (Lock, error) {
	return BuildLock(c, envs)
}

// ReissueLockScoped is ReissueLock.
func (c Catalog) ReissueLockScoped(envs []environment.Environment, previous Lock, sources GenerationPinSource) (Lock, error) {
	return ReissueLock(c, envs, previous, sources)
}

// UpdateRuntimeLockScoped replaces the Runtime resolution of a valid lock while
// retaining its generation pins and optional extensions.
func UpdateRuntimeLockScoped(c Catalog, envs []environment.Environment, previous Lock) (Lock, error) {
	if err := validatePluginLock(previous); err != nil {
		return Lock{}, err
	}
	rebuilt, err := c.BuildLockScoped(envs)
	if err != nil {
		return Lock{}, err
	}
	for i := range rebuilt.Environments {
		current := &rebuilt.Environments[i]
		prior, ok := previous.environment(current.Environment)
		if !ok {
			continue
		}
		for j := range current.Plugins {
			pin := &current.Plugins[j]
			for _, old := range prior.Plugins {
				buildPlan := old.BuildPlanFingerprint
				old.BuildPlanFingerprint = ""
				if *pin == old {
					pin.BuildPlanFingerprint = buildPlan
					break
				}
			}
		}
	}
	previous.Environments = rebuilt.Environments
	return previous, nil
}
