package model

import "time"

type ProtocolTier string

const (
	TierNominal    ProtocolTier = "Nominal"
	TierAdvisory   ProtocolTier = "Advisory"
	TierRestricted ProtocolTier = "Restricted"
	TierLockdown   ProtocolTier = "Lockdown"
)

func (t ProtocolTier) Rank() int {
	switch t {
	case TierNominal:
		return 0
	case TierAdvisory:
		return 1
	case TierRestricted:
		return 2
	case TierLockdown:
		return 3
	default:
		return 0
	}
}

type State struct {
	PowerCoreLevel       float64      `json:"power_core_lvl"`
	NeuralSyncIndex      float64      `json:"sync_idx"`
	ContainmentStability float64      `json:"csi"`
	ActivityFlux         float64      `json:"activity_flux"`
	StructuralIntegrity  float64      `json:"struct_integ"`
	ProtocolTier         ProtocolTier `json:"protocol_tier"`
	OperatorThreshold    float64      `json:"operator_thresh"`
	SessionUptimeSeconds float64      `json:"uptime_seconds"`
	StartedAt            time.Time    `json:"started_at"`
	Timestamp            time.Time    `json:"timestamp"`
}

type Effects struct {
	GrowthDampen   float64
	ForceFluxDecay bool
	HaltWear       bool
	RecoveryMode   bool
}

func NoEffects() Effects {
	return Effects{GrowthDampen: 1.0}
}

type LimitsView struct {
	PowerCoreLvlLLimit float64 `json:"power_core_lvl_l_limit"`
	CSIHLimit          float64 `json:"csi_h_limit"`
	CSIHHLimit         float64 `json:"csi_hh_limit"`
}

type StateMessage struct {
	Type   string     `json:"type"` // always "state"
	State  State      `json:"state"`
	Limits LimitsView `json:"limits"`
}

type Event struct {
	ID        int64     `json:"id"`
	Timestamp time.Time `json:"timestamp"`
	EventType string    `json:"event_type"`
	OldValue  string    `json:"old_value"`
	NewValue  string    `json:"new_value"`
	Detail    string    `json:"detail"`
}
