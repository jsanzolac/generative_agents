package validator

import "testing"

func TestValidationOverallStatusFailsOnAnyNonPassCheck(t *testing.T) {
	checks := []ValidationCheck{
		{Name: "a", Status: "pass"},
		{Name: "b", Status: "fail"},
	}
	if got := validationOverallStatus(checks); got != "fail" {
		t.Fatalf("expected fail overall status, got %q", got)
	}
}

func TestValidationOverallStatusPassesWhenAllChecksPass(t *testing.T) {
	checks := []ValidationCheck{
		{Name: "a", Status: "pass"},
		{Name: "b", Status: "pass"},
	}
	if got := validationOverallStatus(checks); got != "pass" {
		t.Fatalf("expected pass overall status, got %q", got)
	}
}

func TestCompareCheckFailsOnMismatch(t *testing.T) {
	check := compareCheck("restart_equivalence", &ComparisonReport{
		Mismatches: []MovementMismatch{{Persona: "Maria", Field: "movement"}},
	}, "test")
	if check.Status != "fail" {
		t.Fatalf("expected fail compare check, got %#v", check)
	}
}
