package im

import (
	"fmt"

	"github.com/SkyMythos-ai/skybot/internal/domain"
)

// InboundMessage normalizes a message received from any enterprise IM group or DM.
type InboundMessage struct {
	Channel string `json:"channel"`
	Sender  string `json:"sender"`
	Room    string `json:"room"`
	Text    string `json:"text"`
}

// ApprovalCard represents a structured approval payload formatted for the target IM platform.
type ApprovalCard struct {
	Channel     string         `json:"channel"`
	Platform    string         `json:"platform"`
	TaskID      string         `json:"taskId"`
	Title       string         `json:"title"`
	Summary     string         `json:"summary"`
	Action      string         `json:"action"`
	ImpactScope string         `json:"impactScope"`
	Payload     map[string]any `json:"payload"`
}

// IMPlugin defines the open extension contract for integrating enterprise IM platforms.
type IMPlugin interface {
	ID() string
	Name() string
	BuildApprovalCard(task domain.Task) ApprovalCard
	ParseInbound(payload []byte) (InboundMessage, error)
}

// Registry stores registered IM adapters by ID.
type Registry struct {
	plugins map[string]IMPlugin
	order   []string
}

// NewRegistry returns a Registry preloaded with Feishu, DingTalk, WeCom, and Slack adapters.
func NewRegistry() *Registry {
	reg := &Registry{plugins: make(map[string]IMPlugin)}
	for _, p := range []IMPlugin{
		feishuPlugin{},
		dingTalkPlugin{},
		weComPlugin{},
		slackPlugin{},
	} {
		reg.Register(p)
	}
	return reg
}

// Register adds or replaces an IMPlugin in the registry.
func (r *Registry) Register(p IMPlugin) {
	if _, exists := r.plugins[p.ID()]; !exists {
		r.order = append(r.order, p.ID())
	}
	r.plugins[p.ID()] = p
}

// Get fetches an IMPlugin by ID.
func (r *Registry) Get(id string) (IMPlugin, error) {
	p, ok := r.plugins[id]
	if !ok {
		return nil, fmt.Errorf("unknown IM adapter %q (supported: %v)", id, r.order)
	}
	return p, nil
}

// List returns registered plugins in deterministic order.
func (r *Registry) List() []IMPlugin {
	out := make([]IMPlugin, 0, len(r.order))
	for _, id := range r.order {
		out = append(out, r.plugins[id])
	}
	return out
}
