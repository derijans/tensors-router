package backendsettings

type Source string

const (
	SourceConfigFile Source = "config"
	SourceDatabase   Source = "database"
)

type Reason string

const (
	ReasonForceDisabled Reason = "force_disabled"
	ReasonNeverEnabled  Reason = "never_enabled"
	ReasonSwitchedOff   Reason = "switched_off"
	ReasonEnabled       Reason = "enabled"
)

type Decision struct {
	Source Source
	Reason Reason
}

func (decision Decision) Locked() bool {
	return decision.Reason == ReasonForceDisabled
}

func Decide(management Switch, forceDisabled bool) Decision {
	switch {
	case forceDisabled:
		return Decision{Source: SourceConfigFile, Reason: ReasonForceDisabled}
	case management.Enabled:
		return Decision{Source: SourceDatabase, Reason: ReasonEnabled}
	case management.ChangedAt.IsZero():
		return Decision{Source: SourceConfigFile, Reason: ReasonNeverEnabled}
	default:
		return Decision{Source: SourceConfigFile, Reason: ReasonSwitchedOff}
	}
}
