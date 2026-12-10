package im

import (
	"testing"

	"github.com/SkyMythos-ai/skybot/internal/domain"
)

func TestRegistryAndAllAdapters(t *testing.T) {
	reg := NewRegistry()
	list := reg.List()
	if len(list) != 4 {
		t.Fatalf("expected 4 adapters, got %d", len(list))
	}

	sampleTask := domain.Task{
		ID:           "task-101",
		Title:        "发布结算接口补丁",
		EmployeeName: "后端研发专员",
		Approval: &domain.Approval{
			Action:      "创建 Git 合并请求",
			ImpactScope: "settlement 模块",
		},
	}

	inboundCases := map[string][]byte{
		"feishu":   []byte(`{"sender":"张三","text":"@SkyBot 排查订单超时"}`),
		"dingtalk": []byte(`{"senderNick":"李四","text":{"content":"@SkyBot 修复支付回调"}}`),
		"wecom":    []byte(`{"FromUserName":"王五","Content":"@数字员工 核对昨日账单"}`),
		"slack":    []byte(`{"user_name":"alice","text":"@SkyBot review PR #42"}`),
	}

	for _, plugin := range list {
		card := plugin.BuildApprovalCard(sampleTask)
		if card.Channel != plugin.ID() || len(card.Payload) == 0 {
			t.Fatalf("invalid approval card for %s: %+v", plugin.ID(), card)
		}
		msg, err := plugin.ParseInbound(inboundCases[plugin.ID()])
		if err != nil {
			t.Fatalf("ParseInbound(%s) error: %v", plugin.ID(), err)
		}
		if msg.Text == "" || msg.Sender == "" {
			t.Fatalf("expected parsed text and sender for %s, got %+v", plugin.ID(), msg)
		}
	}
}
