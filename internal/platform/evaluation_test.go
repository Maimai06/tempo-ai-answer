package platform

import (
	"context"
	"github.com/Maimai06/tempo-ai-answer/internal/core"
	"testing"
)

func TestEvaluationWaitsForTerminalPhaseDespiteExistingTrials(t *testing.T) {
	page := &fakePage{responses: []response{resp(`null`), resp(`"ticket"`), resp(`{"containerPhase":"running","passFlag":false,"trialSetList":[{"passed":true}]}`), resp(`{"containerPhase":"succeeded","passFlag":true,"trialSetList":[{"passed":true}]}`)}}
	client := Client{Page: page, BaseURL: "https://example.invalid/"}
	result, err := client.Evaluate(context.Background(), "one", []core.Code{{Path: "A.java", Code: "class A {}"}})
	if err != nil || !result.Passed || result.Phase != "succeeded" || len(page.responses) != 0 {
		t.Fatalf("accepted unfinished result: %+v err=%v remaining=%d", result, err, len(page.responses))
	}
}
