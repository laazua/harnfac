package domain

import "testing"

func TestEnumValidation(t *testing.T) {
	tests := []struct {
		name  string
		valid func(string) bool
		good  []string
		bad   []string
	}{
		{"confidence", func(v string) bool { return Confidence(v).Valid() }, []string{"confirmed", "inferred", "assumed", "unknown"}, []string{"", "maybe"}},
		{"project type", func(v string) bool { return ProjectType(v).Valid() }, []string{"web", "backend", "fullstack", "mobile", "desktop", "cli", "library", "unknown"}, []string{"", "mainframe"}},
		{"module status", func(v string) bool { return ModuleStatus(v).Valid() }, []string{"draft", "under_review", "approved", "frozen", "deprecated"}, []string{"", "done"}},
		{"task status", func(v string) bool { return TaskStatus(v).Valid() }, []string{"pending", "ready", "developing", "testing", "blocked", "accepted"}, []string{"", "done"}},
		{"severity", func(v string) bool { return Severity(v).Valid() }, []string{"critical", "high", "medium", "low"}, []string{"", "huge"}},
		{"dependency type", func(v string) bool { return DependencyType(v).Valid() }, []string{"compile", "contract", "runtime"}, []string{"", "link"}},
		{"delivery", func(v string) bool { return Delivery(v).Valid() }, []string{"sync", "async"}, []string{"", "later"}},
		{"interface kind", func(v string) bool { return InterfaceKind(v).Valid() }, []string{"api", "event", "data"}, []string{"", "socket"}},
		{"http method", func(v string) bool { return HTTPMethod(v).Valid() }, []string{"GET", "POST", "PUT", "PATCH", "DELETE"}, []string{"", "FETCH"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			for _, value := range tt.good {
				if !tt.valid(value) {
					t.Errorf("%q should be valid", value)
				}
			}
			for _, value := range tt.bad {
				if tt.valid(value) {
					t.Errorf("%q should be invalid", value)
				}
			}
		})
	}
}

func TestQualityDimensionsAreUnique(t *testing.T) {
	seen := make(map[string]struct{}, len(QualityDimensions))
	for _, dimension := range QualityDimensions {
		if _, ok := seen[dimension]; ok {
			t.Fatalf("duplicate dimension %q", dimension)
		}
		seen[dimension] = struct{}{}
	}
	if len(QualityDimensions) != 7 {
		t.Fatalf("QualityDimensions length = %d, want 7", len(QualityDimensions))
	}
}
