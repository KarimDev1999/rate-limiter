package app

import (
	"fmt"
	"sync"

	"rate-limiter/internal/domain"
)

type ConfigManager struct {
	mu    sync.RWMutex
	rules map[string]domain.Rule
}

func NewConfigManager() *ConfigManager {
	return &ConfigManager{
		rules: make(map[string]domain.Rule),
	}
}

func (c *ConfigManager) LoadRules(rules []domain.Rule) error {
	newRules := make(map[string]domain.Rule, len(rules))
	for _, rule := range rules {
		if err := rule.Validate(); err != nil {
			return err
		}
		newRules[rule.Name] = rule
	}
	c.mu.Lock()
	c.rules = newRules
	c.mu.Unlock()
	return nil
}

func (c *ConfigManager) GetRule(name string) (domain.Rule, error) {
	c.mu.RLock()
	defer c.mu.RUnlock()
	rule, ok := c.rules[name]
	if !ok {
		return domain.Rule{}, fmt.Errorf("rule %q not found", name)
	}
	return rule, nil
}

func (c *ConfigManager) ListRules() map[string]domain.Rule {
	c.mu.RLock()
	defer c.mu.RUnlock()
	out := make(map[string]domain.Rule, len(c.rules))
	for k, v := range c.rules {
		out[k] = v
	}
	return out
}
