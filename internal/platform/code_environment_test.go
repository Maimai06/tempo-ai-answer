package platform

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/Maimai06/tempo-ai-answer/internal/core"
)

func jdbcFixture(password string) string {
	return `class JDBCUtils { private static Connection getConnection() {
        Connection conn=null; Class.forName("fixture.Driver");
        String url="jdbc:mysql://fixture.invalid/lab";
        conn=DriverManager.getConnection(url,"fixture-user","` + password + `");
        return conn;
    } void keepBusinessMethod() {} }`
}

func TestEnvironmentRepairUsesOnlyPassedSameCourseAndNeverWrites(t *testing.T) {
	for _, sameCourse := range []bool{true, false} {
		target := core.Step{ID: "one", CourseID: "course", Type: "code", Info: core.QuestionInfo{Codes: []core.Code{{Path: "JDBCUtils.java", Code: jdbcFixture("old-placeholder")}}}, Trials: []core.Trial{{Actual: "java.sql.SQLException: Access denied for user", Passed: false}}}
		candidate := core.Step{ID: "reference", CourseID: "course", Passed: true, Info: core.QuestionInfo{Codes: []core.Code{{Path: "JDBCUtils.java", Code: jdbcFixture("verified-placeholder")}}}}
		if !sameCourse {
			candidate.CourseID = "different-course"
		}
		encoded, _ := json.Marshal(candidate)
		page := &fakePage{responses: []response{resp(`{"rows":[{"stepId":"reference","finished":true},{"stepId":"unpassed","finished":false}]}`), resp(string(encoded))}}
		client := Client{Page: page, BaseURL: "https://example.invalid/", ClassroomID: "class"}
		repaired, notice, err := client.RepairCodeEnvironment(context.Background(), target)
		if err != nil {
			t.Fatal(err)
		}
		if changed := strings.Contains(repaired.Info.Codes[0].Code, "verified-placeholder"); changed != sameCourse {
			t.Fatal("cross-course configuration was accepted or valid reference was rejected")
		}
		if sameCourse && notice == "" {
			t.Fatal("missing repair notice")
		}
		if !strings.Contains(target.Info.Codes[0].Code, "old-placeholder") {
			t.Fatal("original saved source mutated")
		}
		if len(page.calls) != 2 {
			t.Fatal("read unpassed reference or issued unexpected requests")
		}
		for _, call := range page.calls {
			if !strings.Contains(call, `"method":"GET"`) || strings.Contains(call, "/challenge/save") || strings.Contains(call, "verification/start") {
				t.Fatal("environment repair must be read only")
			}
		}
	}
}

func TestEnvironmentRepairRequiresConfirmedAuthenticationFailure(t *testing.T) {
	client := Client{Page: &fakePage{}, BaseURL: "https://example.invalid/"}
	step := core.Step{Type: "code", CourseID: "course", Trials: []core.Trial{{Actual: "Main.java:2: error: missing brace"}}}
	_, notice, err := client.RepairCodeEnvironment(context.Background(), step)
	if err != nil || notice != "" {
		t.Fatal("looked up credentials for an unrelated compiler failure")
	}
}
