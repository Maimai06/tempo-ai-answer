package platform

import (
	"context"
	"errors"
	"github.com/Maimai06/tempo-ai-answer/internal/codemerge"
	"github.com/Maimai06/tempo-ai-answer/internal/core"
	"strings"
)

// RepairCodeEnvironment 为已确认的数据库认证错误读取同实验已通过配置，不保存或评测。
func (c *Client) RepairCodeEnvironment(ctx context.Context, step core.Step) (core.Step, string, error) {
	denied := false
	for _, trial := range step.Trials {
		if !trial.Passed && strings.Contains(trial.Actual, "java.sql.") && strings.Contains(trial.Actual, "Access denied for user") {
			denied = true
		}
	}
	if step.Type != "code" || step.CourseID == "" || !denied {
		return step, "", nil
	}
	refs, err := c.ListSteps(ctx, string(step.CourseID))
	if err != nil {
		return step, "", err
	}
	repairs := map[int]string{}
	reads := 0
	for _, ref := range refs {
		if !ref.Finished || ref.ID == step.ID {
			continue
		}
		reads++
		if reads > 12 {
			break
		}
		var candidate core.Step
		if err := c.API(ctx, "/tt-course-challenge/challenge", "GET", vals("courseStepId", string(ref.ID), "classroomId", c.ClassroomID), &candidate); err != nil {
			return step, "", err
		}
		if !candidate.Passed || candidate.CourseID != step.CourseID {
			continue
		}
		for i, target := range step.Info.Codes {
			for _, reference := range candidate.Info.Codes {
				repaired, ok := codemerge.RepairJDBCConnection(target.Code, reference.Code)
				if !ok {
					continue
				}
				if previous, exists := repairs[i]; exists && previous != repaired {
					return step, "", errors.New("同实验存在不同的已通过连接配置，无法唯一确认，未自动修改")
				}
				repairs[i] = repaired
			}
		}
	}
	if len(repairs) == 0 {
		return step, "", nil
	}
	prepared := core.NewSnapshot(step).Step()
	for i, code := range repairs {
		prepared.Info.Codes[i].Code = code
	}
	return prepared, "已从同一实验已通过的关卡恢复匹配的数据库连接配置；只修正连接方法，将在本轮提交后验证。", nil
}
