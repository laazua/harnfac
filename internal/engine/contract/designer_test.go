package contract_test

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"harnfac/internal/domain"
	"harnfac/internal/engine/contract"
)

type fakeLLM struct {
	resp    domain.LLMResponse
	err     error
	lastReq domain.LLMRequest
}

func (f *fakeLLM) Complete(_ context.Context, req domain.LLMRequest) (domain.LLMResponse, error) {
	f.lastReq = req
	if f.err != nil {
		return domain.LLMResponse{}, f.err
	}
	return f.resp, nil
}

func readFixture(t *testing.T, name string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("..", "..", "..", "testdata", "llm", name))
	if err != nil {
		t.Fatalf("read fixture: %v", err)
	}
	return string(data)
}

func readGolden(t *testing.T, name string) domain.ContractSet {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatalf("read golden: %v", err)
	}
	var set domain.ContractSet
	if err := json.Unmarshal(data, &set); err != nil {
		t.Fatalf("unmarshal golden: %v", err)
	}
	return set
}

func validModuleMap() domain.ModuleMap {
	return domain.ModuleMap{Modules: []domain.Module{
		{
			ID: "order-module", Responsibility: "Own orders", Scope: []string{"orders"},
			Owns: []string{"Order"},
			Provides: []domain.InterfaceRef{
				{ID: "order.create", Kind: domain.InterfaceAPI, Description: "Create an order"},
			},
			Consumes:     []domain.DependencyRef{{Module: "user-module", Interface: "user.get", Type: domain.DependencyContract}},
			Dependencies: []string{"user-module"},
			Deliverables: []string{"order service"},
			Acceptance:   []string{"order can be created"},
		},
		{
			ID: "user-module", Responsibility: "Own users", Scope: []string{"users"},
			Owns: []string{"User"},
			Provides: []domain.InterfaceRef{
				{ID: "user.get", Kind: domain.InterfaceAPI, Description: "Read a user"},
			},
			Deliverables: []string{"user service"},
			Acceptance:   []string{"user can be read"},
		},
	}}
}

func TestDesignValid(t *testing.T) {
	llm := &fakeLLM{resp: domain.LLMResponse{Content: readFixture(t, "contract-valid.json")}}
	d := contract.New(llm, "fixture-model")
	got, err := d.Design(context.Background(), validModuleMap())
	if err != nil {
		t.Fatalf("Design() error: %v", err)
	}
	want := readGolden(t, "valid.golden.json")
	if !reflect.DeepEqual(got, want) {
		gj, _ := json.MarshalIndent(got, "", "  ")
		wj, _ := json.MarshalIndent(want, "", "  ")
		t.Fatalf("mismatch\n got: %s\nwant: %s", gj, wj)
	}
}

func TestDesignRejectsInvalidInput(t *testing.T) {
	d := contract.New(&fakeLLM{}, "m")
	_, err := d.Design(context.Background(), domain.ModuleMap{})
	if domain.CodeOf(err) != domain.CodeContractViolation {
		t.Fatalf("CodeOf() = %q, want %q, err=%v", domain.CodeOf(err), domain.CodeContractViolation, err)
	}
}

func TestDesignRejectsNilLLM(t *testing.T) {
	d := contract.New(nil, "m")
	_, err := d.Design(context.Background(), validModuleMap())
	if domain.CodeOf(err) != domain.CodeInvalidInput {
		t.Fatalf("CodeOf() = %q, want %q", domain.CodeOf(err), domain.CodeInvalidInput)
	}
}

func TestDesignLLMError(t *testing.T) {
	d := contract.New(&fakeLLM{err: os.ErrClosed}, "m")
	_, err := d.Design(context.Background(), validModuleMap())
	if domain.CodeOf(err) != domain.CodeLLMFailure {
		t.Fatalf("CodeOf() = %q, want %q, err=%v", domain.CodeOf(err), domain.CodeLLMFailure, err)
	}
}

func TestDesignIllegalLLMResponse(t *testing.T) {
	tests := []struct {
		name    string
		content string
		want    domain.Code
	}{
		{"empty", "", domain.CodeLLMFailure},
		{"bad json", "{", domain.CodeLLMFailure},
		{"unknown field", `{"version":"1.0.0","global_schema":"g","modules":[],"extra":1}`, domain.CodeLLMFailure},
		{"trailing", `{"version":"1.0.0","global_schema":"g","modules":[{"module":"m","version":"1.0.0","status":"draft","provides":[{"id":"p","kind":"data","description":"d"}],"owns":["E"],"constraints":["c"],"acceptance":["a"]}]} {}`, domain.CodeLLMFailure},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			d := contract.New(&fakeLLM{resp: domain.LLMResponse{Content: tt.content}}, "m")
			_, err := d.Design(context.Background(), validModuleMap())
			if err == nil {
				t.Fatal("expected error")
			}
			if got := domain.CodeOf(err); got != tt.want {
				t.Fatalf("CodeOf() = %q, want %q, err=%v", got, tt.want, err)
			}
		})
	}
}

func TestDesignRejectsFrozenStatus(t *testing.T) {
	content := `{
  "version":"1.0.0","global_schema":"global-schema.yaml",
  "modules":[
    {"module":"order-module","version":"1.0.0","status":"frozen","provides":[{"id":"order.create","kind":"api","description":"d"}],"consumes":[{"module":"user-module","interface":"user.get","type":"contract"}],"owns":["Order"],"constraints":["c"],"acceptance":["a"]},
    {"module":"user-module","version":"1.0.0","status":"draft","provides":[{"id":"user.get","kind":"api","description":"d"}],"owns":["User"],"constraints":["c"],"acceptance":["a"]}
  ],
  "apis":[
    {"id":"order.create","module":"order-module","method":"POST","path":"/orders","response_schema":"Order"},
    {"id":"user.get","module":"user-module","method":"GET","path":"/users/{id}","response_schema":"User"}
  ]
}`
	d := contract.New(&fakeLLM{resp: domain.LLMResponse{Content: content}}, "m")
	_, err := d.Design(context.Background(), validModuleMap())
	if domain.CodeOf(err) != domain.CodeContractViolation {
		t.Fatalf("CodeOf() = %q, want %q, err=%v", domain.CodeOf(err), domain.CodeContractViolation, err)
	}
}

func TestDesignRejectsMissingProvide(t *testing.T) {
	content := `{
  "version":"1.0.0","global_schema":"global-schema.yaml",
  "modules":[
    {"module":"order-module","version":"1.0.0","status":"draft","provides":[{"id":"other.api","kind":"api","description":"d"}],"consumes":[],"owns":["Order"],"constraints":["c"],"acceptance":["a"]},
    {"module":"user-module","version":"1.0.0","status":"draft","provides":[{"id":"user.get","kind":"api","description":"d"}],"owns":["User"],"constraints":["c"],"acceptance":["a"]}
  ],
  "apis":[
    {"id":"other.api","module":"order-module","method":"POST","path":"/orders","response_schema":"Order"},
    {"id":"user.get","module":"user-module","method":"GET","path":"/users/{id}","response_schema":"User"}
  ]
}`
	d := contract.New(&fakeLLM{resp: domain.LLMResponse{Content: content}}, "m")
	_, err := d.Design(context.Background(), validModuleMap())
	if domain.CodeOf(err) != domain.CodeContractViolation {
		t.Fatalf("CodeOf() = %q, want %q, err=%v", domain.CodeOf(err), domain.CodeContractViolation, err)
	}
}

func TestDesignRejectsDuplicateRoute(t *testing.T) {
	content := `{
  "version":"1.0.0","global_schema":"global-schema.yaml",
  "modules":[
    {"module":"order-module","version":"1.0.0","status":"draft","provides":[{"id":"order.create","kind":"api","description":"d"}],"consumes":[],"owns":["Order"],"constraints":["c"],"acceptance":["a"]},
    {"module":"user-module","version":"1.0.0","status":"draft","provides":[{"id":"user.get","kind":"api","description":"d"}],"owns":["User"],"constraints":["c"],"acceptance":["a"]}
  ],
  "apis":[
    {"id":"order.create","module":"order-module","method":"POST","path":"/orders","response_schema":"Order"},
    {"id":"user.get","module":"user-module","method":"POST","path":"/orders","response_schema":"User"}
  ]
}`
	d := contract.New(&fakeLLM{resp: domain.LLMResponse{Content: content}}, "m")
	_, err := d.Design(context.Background(), validModuleMap())
	if domain.CodeOf(err) != domain.CodeContractViolation {
		t.Fatalf("CodeOf() = %q, want %q, err=%v", domain.CodeOf(err), domain.CodeContractViolation, err)
	}
}

func TestDesignRejectsOwnershipConflict(t *testing.T) {
	content := `{
  "version":"1.0.0","global_schema":"global-schema.yaml",
  "modules":[
    {"module":"order-module","version":"1.0.0","status":"draft","provides":[{"id":"order.create","kind":"api","description":"d"}],"consumes":[],"owns":["Order"],"constraints":["c"],"acceptance":["a"]},
    {"module":"user-module","version":"1.0.0","status":"draft","provides":[{"id":"user.get","kind":"api","description":"d"}],"owns":["Order"],"constraints":["c"],"acceptance":["a"]}
  ],
  "apis":[
    {"id":"order.create","module":"order-module","method":"POST","path":"/orders","response_schema":"Order"},
    {"id":"user.get","module":"user-module","method":"GET","path":"/users/{id}","response_schema":"User"}
  ]
}`
	d := contract.New(&fakeLLM{resp: domain.LLMResponse{Content: content}}, "m")
	_, err := d.Design(context.Background(), validModuleMap())
	if domain.CodeOf(err) != domain.CodeContractViolation {
		t.Fatalf("CodeOf() = %q, want %q, err=%v", domain.CodeOf(err), domain.CodeContractViolation, err)
	}
}

func TestDesignRejectsIllegalRef(t *testing.T) {
	content := `{
  "version":"1.0.0","global_schema":"global-schema.yaml",
  "modules":[
    {"module":"order-module","version":"1.0.0","status":"draft","provides":[{"id":"order.create","kind":"api","description":"d"}],"consumes":[],"owns":["Order"],"constraints":["c"],"acceptance":["a"]},
    {"module":"user-module","version":"1.0.0","status":"draft","provides":[{"id":"user.get","kind":"api","description":"d"}],"owns":["User"],"constraints":["c"],"acceptance":["a"]}
  ],
  "apis":[
    {"id":"order.create","module":"ghost-module","method":"POST","path":"/orders","response_schema":"Order"},
    {"id":"user.get","module":"user-module","method":"GET","path":"/users/{id}","response_schema":"User"}
  ]
}`
	d := contract.New(&fakeLLM{resp: domain.LLMResponse{Content: content}}, "m")
	_, err := d.Design(context.Background(), validModuleMap())
	if domain.CodeOf(err) != domain.CodeContractViolation {
		t.Fatalf("CodeOf() = %q, want %q, err=%v", domain.CodeOf(err), domain.CodeContractViolation, err)
	}
}

func TestDesignStable(t *testing.T) {
	llm := &fakeLLM{resp: domain.LLMResponse{Content: readFixture(t, "contract-valid.json")}}
	d := contract.New(llm, "m")
	a, err := d.Design(context.Background(), validModuleMap())
	if err != nil {
		t.Fatal(err)
	}
	b, err := d.Design(context.Background(), validModuleMap())
	if err != nil {
		t.Fatal(err)
	}
	ja, _ := json.Marshal(a)
	jb, _ := json.Marshal(b)
	if string(ja) != string(jb) {
		t.Fatalf("unstable output:\n%s\n%s", ja, jb)
	}
}

func TestDesignRejectsUnresolvableSchemaRef(t *testing.T) {
	content := `{
  "version":"1.0.0","global_schema":"global-schema.yaml",
  "modules":[
    {"module":"order-module","version":"1.0.0","status":"draft","provides":[{"id":"order.create","kind":"api","description":"d"}],"consumes":[],"owns":["Order"],"constraints":["c"],"acceptance":["a"]},
    {"module":"user-module","version":"1.0.0","status":"draft","provides":[{"id":"user.get","kind":"api","description":"d"}],"owns":["User"],"constraints":["c"],"acceptance":["a"]}
  ],
  "apis":[
    {"id":"order.create","module":"order-module","method":"POST","path":"/orders","request_schema":"MissingRequest","response_schema":"Order"},
    {"id":"user.get","module":"user-module","method":"GET","path":"/users/{id}","response_schema":"User"}
  ]
}`
	d := contract.New(&fakeLLM{resp: domain.LLMResponse{Content: content}}, "m")
	_, err := d.Design(context.Background(), validModuleMap())
	if domain.CodeOf(err) != domain.CodeContractViolation {
		t.Fatalf("CodeOf() = %q, want %q, err=%v", domain.CodeOf(err), domain.CodeContractViolation, err)
	}
}

func TestDesignRejectsUnknownAPIErrorCode(t *testing.T) {
	content := `{
  "version":"1.0.0","global_schema":"global-schema.yaml",
  "modules":[
    {"module":"order-module","version":"1.0.0","status":"draft","provides":[{"id":"order.create","kind":"api","description":"d"}],"consumes":[],"owns":["Order"],"constraints":["c"],"acceptance":["a"]},
    {"module":"user-module","version":"1.0.0","status":"draft","provides":[{"id":"user.get","kind":"api","description":"d"}],"owns":["User"],"constraints":["c"],"acceptance":["a"]}
  ],
  "apis":[
    {"id":"order.create","module":"order-module","method":"POST","path":"/orders","response_schema":"Order","errors":["MISSING_CODE"]},
    {"id":"user.get","module":"user-module","method":"GET","path":"/users/{id}","response_schema":"User"}
  ]
}`
	d := contract.New(&fakeLLM{resp: domain.LLMResponse{Content: content}}, "m")
	_, err := d.Design(context.Background(), validModuleMap())
	if domain.CodeOf(err) != domain.CodeContractViolation {
		t.Fatalf("CodeOf() = %q, want %q, err=%v", domain.CodeOf(err), domain.CodeContractViolation, err)
	}
}

func TestDesignRejectsUnknownConsumedInterface(t *testing.T) {
	content := `{
  "version":"1.0.0","global_schema":"global-schema.yaml",
  "modules":[
    {"module":"order-module","version":"1.0.0","status":"draft","provides":[{"id":"order.create","kind":"api","description":"d"}],"consumes":[{"module":"user-module","interface":"user.missing","type":"contract"}],"owns":["Order"],"constraints":["c"],"acceptance":["a"]},
    {"module":"user-module","version":"1.0.0","status":"draft","provides":[{"id":"user.get","kind":"api","description":"d"}],"owns":["User"],"constraints":["c"],"acceptance":["a"]}
  ],
  "apis":[
    {"id":"order.create","module":"order-module","method":"POST","path":"/orders","response_schema":"Order"},
    {"id":"user.get","module":"user-module","method":"GET","path":"/users/{id}","response_schema":"User"}
  ]
}`
	d := contract.New(&fakeLLM{resp: domain.LLMResponse{Content: content}}, "m")
	_, err := d.Design(context.Background(), validModuleMap())
	if domain.CodeOf(err) != domain.CodeContractViolation {
		t.Fatalf("CodeOf() = %q, want %q, err=%v", domain.CodeOf(err), domain.CodeContractViolation, err)
	}
}

func TestDesignRejectsOrphanAPIContract(t *testing.T) {
	content := `{
  "version":"1.0.0","global_schema":"global-schema.yaml",
  "modules":[
    {"module":"order-module","version":"1.0.0","status":"draft","provides":[{"id":"order.create","kind":"api","description":"d"}],"consumes":[],"owns":["Order"],"constraints":["c"],"acceptance":["a"]},
    {"module":"user-module","version":"1.0.0","status":"draft","provides":[{"id":"user.get","kind":"api","description":"d"}],"owns":["User"],"constraints":["c"],"acceptance":["a"]}
  ],
  "apis":[
    {"id":"order.create","module":"order-module","method":"POST","path":"/orders","response_schema":"Order"},
    {"id":"order.extra","module":"order-module","method":"POST","path":"/orders/extra","response_schema":"Order"},
    {"id":"user.get","module":"user-module","method":"GET","path":"/users/{id}","response_schema":"User"}
  ]
}`
	d := contract.New(&fakeLLM{resp: domain.LLMResponse{Content: content}}, "m")
	_, err := d.Design(context.Background(), validModuleMap())
	if domain.CodeOf(err) != domain.CodeContractViolation {
		t.Fatalf("CodeOf() = %q, want %q, err=%v", domain.CodeOf(err), domain.CodeContractViolation, err)
	}
}

func TestDesignRejectsUnresolvableEventSchema(t *testing.T) {
	content := `{
  "version":"1.0.0","global_schema":"global-schema.yaml",
  "modules":[
    {"module":"order-module","version":"1.0.0","status":"draft","provides":[{"id":"order.created","kind":"event","description":"d"}],"consumes":[],"owns":["Order"],"emits":["order.created"],"constraints":["c"],"acceptance":["a"]},
    {"module":"user-module","version":"1.0.0","status":"draft","provides":[{"id":"user.get","kind":"api","description":"d"}],"owns":["User"],"constraints":["c"],"acceptance":["a"]}
  ],
  "apis":[{"id":"user.get","module":"user-module","method":"GET","path":"/users/{id}","response_schema":"User"}],
  "events":[{"id":"order.created","producer":"order-module","consumers":["user-module"],"version":"1.0.0","schema":"MissingEvent","delivery":"async","idempotent":true}]
}`
	mm := domain.ModuleMap{Modules: []domain.Module{
		{ID: "order-module", Responsibility: "Own orders", Scope: []string{"orders"}, Owns: []string{"Order"}, Provides: []domain.InterfaceRef{{ID: "order.created", Kind: domain.InterfaceEvent, Description: "d"}}, Deliverables: []string{"d"}, Acceptance: []string{"a"}},
		{ID: "user-module", Responsibility: "Own users", Scope: []string{"users"}, Owns: []string{"User"}, Provides: []domain.InterfaceRef{{ID: "user.get", Kind: domain.InterfaceAPI, Description: "d"}}, Deliverables: []string{"d"}, Acceptance: []string{"a"}},
	}}
	d := contract.New(&fakeLLM{resp: domain.LLMResponse{Content: content}}, "m")
	_, err := d.Design(context.Background(), mm)
	if domain.CodeOf(err) != domain.CodeContractViolation {
		t.Fatalf("CodeOf() = %q, want %q, err=%v", domain.CodeOf(err), domain.CodeContractViolation, err)
	}
}

func TestDesignRejectsContractModuleNotInModuleMap(t *testing.T) {
	content := `{
  "version":"1.0.0","global_schema":"global-schema.yaml",
  "modules":[
    {"module":"order-module","version":"1.0.0","status":"draft","provides":[{"id":"order.create","kind":"api","description":"d"}],"consumes":[],"owns":["Order"],"constraints":["c"],"acceptance":["a"]},
    {"module":"user-module","version":"1.0.0","status":"draft","provides":[{"id":"user.get","kind":"api","description":"d"}],"owns":["User"],"constraints":["c"],"acceptance":["a"]},
    {"module":"extra-module","version":"1.0.0","status":"draft","provides":[{"id":"extra.op","kind":"api","description":"d"}],"owns":["Extra"],"constraints":["c"],"acceptance":["a"]}
  ],
  "apis":[
    {"id":"order.create","module":"order-module","method":"POST","path":"/orders","response_schema":"Order"},
    {"id":"user.get","module":"user-module","method":"GET","path":"/users/{id}","response_schema":"User"},
    {"id":"extra.op","module":"extra-module","method":"GET","path":"/extra","response_schema":"Extra"}
  ]
}`
	d := contract.New(&fakeLLM{resp: domain.LLMResponse{Content: content}}, "m")
	_, err := d.Design(context.Background(), validModuleMap())
	if domain.CodeOf(err) != domain.CodeContractViolation {
		t.Fatalf("CodeOf() = %q, want %q, err=%v", domain.CodeOf(err), domain.CodeContractViolation, err)
	}
}
