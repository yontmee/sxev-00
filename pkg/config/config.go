package config

import (
	"fmt"
	"os"
	"sync"
	"time"
	"gopkg.in/yaml.v3"
)

type Server struct {
	Addr string `yaml:"addr"`
}

type Simulation struct {
	TickInterval  time.Duration `yaml:"tick_interval"`
	BaseStability float64       `yaml:"base_stability"`
}


type CSIWeights struct {
	ActivityWeight   float64 `yaml:"activity_weight"`
	RecoveryWeight   float64 `yaml:"recovery_weight"`
	FatigueDecayRate float64 `yaml:"fatigue_decay_rate"`
}

type Tiers struct {
	AdvisoryCSI   float64 `yaml:"advisory_csi"`
	RestrictedCSI float64 `yaml:"restricted_csi"`
	LockdownCSI   float64 `yaml:"lockdown_csi"`
	RecoveryCSI   float64 `yaml:"recovery_csi"`
}

type Limits struct {
	PowerCoreLvlLLimit float64 `yaml:"power_core_lvl_l_limit"`
	CSIHLimit          float64 `yaml:"csi_h_limit"`
	CSIHHLimit         float64 `yaml:"csi_hh_limit"`
}

type Config struct {
	Server            Server     `yaml:"server"`
	Simulation        Simulation `yaml:"simulation"`
	CSIWeights        CSIWeights `yaml:"csi_weights"`
	OperatorThreshold float64    `yaml:"operator_threshold"`
	Tiers             Tiers      `yaml:"tiers"`
	Limits            Limits     `yaml:"limits"`
}

func Default() Config {
	return Config{
		Server: Server{Addr: ":3334"},
		Simulation: Simulation{
			TickInterval:  time.Second,
			BaseStability: 80.0,
		},
		CSIWeights: CSIWeights{
			ActivityWeight:   0.40,
			RecoveryWeight:   0.30,
			FatigueDecayRate: 0.05,
		},
		OperatorThreshold: 0.0,
		Tiers: Tiers{
			AdvisoryCSI:   70.0,
			RestrictedCSI: 50.0,
			LockdownCSI:   30.0,
			RecoveryCSI:   72.0,
		},
		Limits: Limits{
			PowerCoreLvlLLimit: 15.0,
			CSIHLimit:          90.0,
			CSIHHLimit:         95.0,
		},
	}
}

type rawConfig struct {
	Server            Server     `yaml:"server"`
	Simulation        rawSim     `yaml:"simulation"`
	CSIWeights        CSIWeights `yaml:"csi_weights"`
	OperatorThreshold *float64   `yaml:"operator_threshold"`
	Tiers             Tiers      `yaml:"tiers"`
	Limits            Limits     `yaml:"limits"`
}

type rawSim struct {
	TickInterval  string  `yaml:"tick_interval"`
	BaseStability float64 `yaml:"base_stability"`
}

func Load(path string) (Config, error) {
	cfg := Default()

	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return cfg, nil
		}
		return cfg, fmt.Errorf("read config %q: %w", path, err)
	}

	var raw rawConfig
	if err := yaml.Unmarshal(data, &raw); err != nil {
		return cfg, fmt.Errorf("parse config %q: %w", path, err)
	}

	if raw.Server.Addr != "" {
		cfg.Server.Addr = raw.Server.Addr
	}
	if raw.Simulation.TickInterval != "" {
		d, err := time.ParseDuration(raw.Simulation.TickInterval)
		if err != nil {
			return cfg, fmt.Errorf("invalid tick_interval %q: %w", raw.Simulation.TickInterval, err)
		}
		cfg.Simulation.TickInterval = d
	}
	if raw.Simulation.BaseStability != 0 {
		cfg.Simulation.BaseStability = raw.Simulation.BaseStability
	}
	if raw.CSIWeights.ActivityWeight != 0 {
		cfg.CSIWeights.ActivityWeight = raw.CSIWeights.ActivityWeight
	}
	if raw.CSIWeights.RecoveryWeight != 0 {
		cfg.CSIWeights.RecoveryWeight = raw.CSIWeights.RecoveryWeight
	}
	if raw.CSIWeights.FatigueDecayRate != 0 {
		cfg.CSIWeights.FatigueDecayRate = raw.CSIWeights.FatigueDecayRate
	}
	if raw.OperatorThreshold != nil {
		cfg.OperatorThreshold = *raw.OperatorThreshold
	}
	if raw.Tiers.AdvisoryCSI != 0 {
		cfg.Tiers.AdvisoryCSI = raw.Tiers.AdvisoryCSI
	}
	if raw.Tiers.RestrictedCSI != 0 {
		cfg.Tiers.RestrictedCSI = raw.Tiers.RestrictedCSI
	}
	if raw.Tiers.LockdownCSI != 0 {
		cfg.Tiers.LockdownCSI = raw.Tiers.LockdownCSI
	}
	if raw.Tiers.RecoveryCSI != 0 {
		cfg.Tiers.RecoveryCSI = raw.Tiers.RecoveryCSI
	}
	if raw.Limits.PowerCoreLvlLLimit != 0 {
		cfg.Limits.PowerCoreLvlLLimit = raw.Limits.PowerCoreLvlLLimit
	}
	if raw.Limits.CSIHLimit != 0 {
		cfg.Limits.CSIHLimit = raw.Limits.CSIHLimit
	}
	if raw.Limits.CSIHHLimit != 0 {
		cfg.Limits.CSIHHLimit = raw.Limits.CSIHHLimit
	}

	if err := cfg.Validate(); err != nil {
		return cfg, err
	}
	return cfg, nil
}

func (c Config) Validate() error {
	if c.Simulation.TickInterval <= 0 {
		return fmt.Errorf("tick_interval must be > 0")
	}
	if c.Simulation.BaseStability < 0 || c.Simulation.BaseStability > 200 {
		return fmt.Errorf("base_stability out of range [0,200]")
	}
	t := c.Tiers
	if !(t.AdvisoryCSI > t.RestrictedCSI && t.RestrictedCSI > t.LockdownCSI) {
		return fmt.Errorf("tier thresholds must satisfy advisory > restricted > lockdown")
	}
	if t.RecoveryCSI < t.AdvisoryCSI {
		return fmt.Errorf("recovery_csi should be >= advisory_csi for stable hysteresis")
	}
	for name, w := range map[string]float64{
		"activity_weight":    c.CSIWeights.ActivityWeight,
		"recovery_weight":    c.CSIWeights.RecoveryWeight,
		"fatigue_decay_rate": c.CSIWeights.FatigueDecayRate,
	} {
		if w < 0 {
			return fmt.Errorf("%s must be >= 0", name)
		}
	}
	return nil
}

type Store struct {
	mu  sync.RWMutex
	cfg Config
}

func NewStore(cfg Config) *Store {
	return &Store{cfg: cfg}
}

func (s *Store) Get() Config {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.cfg
}

type Update struct {
	OperatorThreshold *float64 `json:"operator_thresh"`
	ActivityWeight    *float64 `json:"activity_weight"`
	RecoveryWeight    *float64 `json:"recovery_weight"`
	FatigueDecayRate  *float64 `json:"fatigue_decay_rate"`
	AdvisoryCSI       *float64 `json:"advisory_csi"`
	RestrictedCSI     *float64 `json:"restricted_csi"`
	LockdownCSI       *float64 `json:"lockdown_csi"`
	RecoveryCSI       *float64 `json:"recovery_csi"`
}

func (s *Store) Apply(u Update) (Config, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	next := s.cfg 
	if u.OperatorThreshold != nil {
		next.OperatorThreshold = *u.OperatorThreshold
	}
	if u.ActivityWeight != nil {
		next.CSIWeights.ActivityWeight = *u.ActivityWeight
	}
	if u.RecoveryWeight != nil {
		next.CSIWeights.RecoveryWeight = *u.RecoveryWeight
	}
	if u.FatigueDecayRate != nil {
		next.CSIWeights.FatigueDecayRate = *u.FatigueDecayRate
	}
	if u.AdvisoryCSI != nil {
		next.Tiers.AdvisoryCSI = *u.AdvisoryCSI
	}
	if u.RestrictedCSI != nil {
		next.Tiers.RestrictedCSI = *u.RestrictedCSI
	}
	if u.LockdownCSI != nil {
		next.Tiers.LockdownCSI = *u.LockdownCSI
	}
	if u.RecoveryCSI != nil {
		next.Tiers.RecoveryCSI = *u.RecoveryCSI
	}

	if err := next.Validate(); err != nil {
		return s.cfg, err
	}
	s.cfg = next
	return s.cfg, nil
}
