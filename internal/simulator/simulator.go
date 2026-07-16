// Package simulator implements the tick-based stat engine. Each Tick advances
// the abstract simulated values by a small amount. Randomness is injected via
// an *rand.Rand so tests can run deterministically.
//
// All values are pure numbers in [0,100]. There is no hardware, no I/O, and no
// real-world output — Tick only mutates in-memory floats.
package simulator

import (
	"math/rand"
	"strconv"
	"sync"
	"time"

	"github.com/yontmee/sxev-00/internal/model"
)

// Tuning holds the per-tick dynamics constants. Kept separate from the app
// config so the simulation's "physics" is self-contained and testable.
type Tuning struct {
	PowerDecayPerTick  float64 // baseline Power Core Lvl drain each tick
	RechargeChance     float64 // probability of a recharge event per tick [0,1]
	RechargeMin        float64 // min recharge magnitude
	RechargeMax        float64 // max recharge magnitude
	FluxPerturbation   float64 // max +/- Activity Flux jitter each tick
	FluxDecayPerTick   float64 // Activity Flux pull-toward-zero under cooldown
	SyncDrift          float64 // max +/- Sync Idx random walk each tick
	WearPerTick        float64 // Structural Integrity loss each tick
	RecoveryRecharge   float64 // extra Power Core Lvl gained per tick in Lockdown
}

// DefaultTuning returns balanced dynamics for a ~1s tick.
func DefaultTuning() Tuning {
	return Tuning{
		PowerDecayPerTick: 0.6,
		RechargeChance:    0.06,
		RechargeMin:       15,
		RechargeMax:       35,
		FluxPerturbation:  8,
		FluxDecayPerTick:  6,
		SyncDrift:         3,
		WearPerTick:       0.02,
		RecoveryRecharge:  2.5,
	}
}

// Simulator owns the mutable state. It is safe for concurrent use: Tick and
// Snapshot both take the lock.
type Simulator struct {
	mu    sync.RWMutex
	state model.State
	tune  Tuning
	rng   *rand.Rand
}

// New creates a Simulator with a fresh session. If rng is nil, a time-seeded
// source is used.
func New(tune Tuning, rng *rand.Rand) *Simulator {
	if rng == nil {
		rng = rand.New(rand.NewSource(time.Now().UnixNano()))
	}
	now := time.Now()
	return &Simulator{
		tune: tune,
		rng:  rng,
		state: model.State{
			PowerCoreLevel:       100,
			NeuralSyncIndex:      50,
			ContainmentStability: 100,
			ActivityFlux:         20,
			StructuralIntegrity:  100,
			ProtocolTier:         model.TierNominal,
			OperatorThreshold:    0,
			StartedAt:            now,
			Timestamp:            now,
		},
	}
}

// TickResult reports whatever the simulator itself generated this tick (e.g. a
// Power Recharge event), so the caller can persist it.
type TickResult struct {
	Events []model.Event
}

// Tick advances the simulation by one step, applying the controller Effects
// from the previous evaluation. When eff.RecoveryMode is set (Lockdown), the
// engine freezes volatile stats and assists recovery so CSI can climb back.
func (s *Simulator) Tick(eff model.Effects) TickResult {
	s.mu.Lock()
	defer s.mu.Unlock()

	var res TickResult
	now := time.Now()
	st := &s.state

	// --- Power Core Lvl -----------------------------------------------------
	// Always drains a little; random recharge events restore it. In recovery
	// mode we add a steady assist so the pod can climb out of Lockdown.
	st.PowerCoreLevel -= s.tune.PowerDecayPerTick
	if eff.RecoveryMode {
		st.PowerCoreLevel += s.tune.RecoveryRecharge
	}
	if s.rng.Float64() < s.tune.RechargeChance {
		amt := s.tune.RechargeMin + s.rng.Float64()*(s.tune.RechargeMax-s.tune.RechargeMin)
		before := st.PowerCoreLevel
		st.PowerCoreLevel += amt
		res.Events = append(res.Events, model.Event{
			EventType: "Power Recharge",
			OldValue:  ftoa(before),
			NewValue:  ftoa(clamp(st.PowerCoreLevel, 0, 100)),
			Detail:    "simulated recharge event",
		})
	}
	st.PowerCoreLevel = clamp(st.PowerCoreLevel, 0, 100)

	// --- Activity Flux ------------------------------------------------------
	// Event-driven jitter, damped by GrowthDampen. Under cooldown/lockdown the
	// forced-decay effect pulls it toward zero.
	if eff.ForceFluxDecay {
		st.ActivityFlux -= s.tune.FluxDecayPerTick
	} else {
		delta := (s.rng.Float64()*2 - 1) * s.tune.FluxPerturbation
		if delta > 0 {
			delta *= eff.GrowthDampen // damp only upward spikes
		}
		st.ActivityFlux += delta
	}
	st.ActivityFlux = clamp(st.ActivityFlux, 0, 100)

	// --- Sync Idx -----------------------------------------------------------
	// Gentle random walk; frozen during recovery mode.
	if !eff.RecoveryMode {
		st.NeuralSyncIndex += (s.rng.Float64()*2 - 1) * s.tune.SyncDrift
		st.NeuralSyncIndex = clamp(st.NeuralSyncIndex, 0, 100)
	}

	// --- Struct Integ -------------------------------------------------------
	// Slow monotonic wear, paused when HaltWear is set.
	if !eff.HaltWear {
		st.StructuralIntegrity -= s.tune.WearPerTick
		st.StructuralIntegrity = clamp(st.StructuralIntegrity, 0, 100)
	}

	// --- Bookkeeping --------------------------------------------------------
	st.SessionUptimeSeconds = now.Sub(st.StartedAt).Seconds()
	st.Timestamp = now

	return res
}

// ApplyControllerOutput records the CSI and tier chosen by the controller so
// the next Snapshot reflects them.
func (s *Simulator) ApplyControllerOutput(csi float64, tier model.ProtocolTier, operatorThreshold float64) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.state.ContainmentStability = csi
	s.state.ProtocolTier = tier
	s.state.OperatorThreshold = operatorThreshold
}

// Snapshot returns a copy of the current state.
func (s *Simulator) Snapshot() model.State {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.state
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

func ftoa(v float64) string {
	return strconv.FormatFloat(v, 'f', 2, 64)
}
