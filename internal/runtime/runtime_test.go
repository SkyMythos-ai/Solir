package runtime

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/SkyMythos-ai/skybot/internal/domain"
)

func TestDemoRuntimeHighRiskDetection(t *testing.T) {
	r := NewRouter()
	res, err := r.Execute(context.Background(), PlanRequest{
		Goal:     "审查订单结算模块并准备提交变更",
		Employee: domain.Employee{ID: "backend-engineer", Name: "后端研发专员", Role: "Backend Engineer"},
		Profile:  domain.ModelProfile{ID: "local-demo", Name: "Local Demo", Provider: "local-demo"},
	})
	if err != nil {
		t.Fatalf("Execute failed: %v", err)
	}
	if !res.NeedsApproval {
		t.Fatalf("expected NeedsApproval=true for high-risk goal")
	}
	if len(res.Logs) == 0 || res.SkillCandidate.Name == "" {
		t.Fatalf("expected logs and skill candidate, got %+v", res)
	}
}

func TestOpenAICompatibleDriver(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/chat/completions" {
			t.Fatalf("unexpected path: %s", r.URL.Path)
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"choices": []map[string]any{
				{
					"message": map[string]string{
						"content": `{"summary":"已完成分析","steps":["步骤1","步骤2"],"needsApproval":false,"skillName":"日志排查技巧","skillWhenToUse":"超时告警时","skillSteps":["查变更","看堆栈"]}`,
					},
				},
			},
		})
	}))
	defer srv.Close()

	driver := NewOpenAICompatible(srv.Client())
	res, err := driver.Execute(context.Background(), PlanRequest{
		Goal:     "分析昨晚接口超时日志",
		Employee: domain.Employee{Name: "运维与业务分析专员", Role: "Ops Analyst"},
		Profile: domain.ModelProfile{
			ID:       "mock",
			Provider: "openai-compatible",
			BaseURL:  srv.URL + "/v1",
			ModelID:  "mock-model",
		},
	})
	if err != nil {
		t.Fatalf("OpenAI Execute failed: %v", err)
	}
	if res.ResultSummary != "已完成分析" || res.SkillCandidate.Name != "日志排查技巧" {
		t.Fatalf("unexpected result: %+v", res)
	}
}
