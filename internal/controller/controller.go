package controller

import (
	"fmt"

	"github.com/yontmee/sxev-00/internal/model"
	"github.com/yontmee/sxev-00/pkg/config"
)

type Decision struct {
	CSI     float64
	Tier    model.ProtocolTier
	Effects model.Effects
	Events  []model.Event
}

type Controller struct {
	prevTier model.ProtocolTier
}

func New() *Controller {
	return &Controller{prevTier: model.TierNominal}
}

//	CSI = BaseStability
//	    - (ActivityFlux      * ActivityWeight)
//	    + (PowerCoreLevel    * RecoveryWeight)
//	    - (UptimeMinutes     * FatigueDecayRate)
//	    + OperatorThreshold_offset
func ComputeCSI(s model.State, cfg config.Config) float64 {
	uptimeMinutes := s.SessionUptimeSeconds / 60.0
	csi := cfg.Simulation.BaseStability -
		(s.ActivityFlux * cfg.CSIWeights.ActivityWeight) +
		(s.PowerCoreLevel * cfg.CSIWeights.RecoveryWeight) -
		(uptimeMinutes * cfg.CSIWeights.FatigueDecayRate) +
		cfg.OperatorThreshold
	return clamp(csi, 0, 100)
}

func (c *Controller) Evaluate(s model.State, cfg config.Config) Decision {
	csi := ComputeCSI(s, cfg)
	next := c.nextTier(csi, cfg)

	var events []model.Event
	if next != c.prevTier {
		events = append(events, model.Event{
			EventType: "Tier Change",
			OldValue:  string(c.prevTier),
			NewValue:  string(next),
			Detail:    fmt.Sprintf("CSI=%.2f", csi),
		})
	}
	c.prevTier = next

	return Decision{
		CSI:     csi,
		Tier:    next,
		Effects: effectsFor(next),
		Events:  events,
	}
}

func (c *Controller) nextTier(csi float64, cfg config.Config) model.ProtocolTier {
	t := cfg.Tiers

	if c.prevTier == model.TierLockdown {
		if csi >= t.RecoveryCSI {
			return model.TierNominal
		}
		return model.TierLockdown
	}

	switch {
	case csi < t.LockdownCSI:
		return model.TierLockdown
	case csi < t.RestrictedCSI:
		return model.TierRestricted
	case csi < t.AdvisoryCSI:
		return model.TierAdvisory
	default:
		return model.TierNominal
	}
}

func effectsFor(t model.ProtocolTier) model.Effects {
	switch t {
	case model.TierAdvisory:
		return model.Effects{GrowthDampen: 0.5}
	case model.TierRestricted:
		return model.Effects{GrowthDampen: 0.25, ForceFluxDecay: true, HaltWear: true}
	case model.TierLockdown:
		return model.Effects{GrowthDampen: 0.0, ForceFluxDecay: true, HaltWear: true, RecoveryMode: true}
	default:
		return model.NoEffects()
	}
}

func clamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}
