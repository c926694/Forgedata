package blackboard

import (
	"context"
	"errors"
	"fmt"

	"github.com/c926694/Forgedata/backend/internal/modules/query"
	"github.com/google/uuid"
	"golang.org/x/sync/errgroup"
)

type Plan struct {
	Action     string
	Objectives []string
	Message    string
	ResultID   string
}

type Verdict struct {
	Approved bool
	Issue    string
	ResultID string
}

type StepEvidence struct {
	ID      string         `json:"id"`
	SQL     string         `json:"statement"`
	Elapsed int64          `json:"elapsed_ms"`
	Count   int            `json:"row_count"`
	Info    map[string]any `json:"evidence"`
}

type Task struct {
	ID        string
	Objective string
	Table     query.Table
	Evidence  StepEvidence
}

type Outcome struct {
	Status  string
	Message string
	Tables  []query.Table
}

type Callbacks struct {
	BuildInput func() map[string]any
	Predict    func(ctx context.Context, action, instruction string, input, out any) error
	RunSubtask func(ctx context.Context, objective string) (query.Table, StepEvidence, string, error)
	OnEvidence func(ev StepEvidence)
	OnEvent    func(stage string, detail map[string]any)
}

// Run 在独立任务板上执行多轮规划、并发查询与结论复核。
func Run(ctx context.Context, cb Callbacks) (Outcome, error) {
	board := []Task{}
	var feedback string
	count := 0
	for range 6 {
		input := cb.BuildInput()
		observations := make([]StepEvidence, 0, len(board))
		for _, t := range board {
			observations = append(observations, t.Evidence)
		}
		input["evidence"] = observations
		input["feedback"] = feedback
		input["remaining"] = 8 - count

		var next Plan
		if err := cb.Predict(ctx, "analysis.plan", `返回 {"action":"create_task","objectives":["完整查询目标"],"message":"","resultId":""}。每次至多三项，独立任务同时提出。objectives 写明具体年月、指标、限定条件和分组。已有充分证据时 action=report，message 给出中文分析。用户必须补充信息时 action=clarify。`, input, &next); err != nil {
			return Outcome{}, err
		}
		switch next.Action {
		case "clarify":
			return Outcome{Status: "clarification", Message: next.Message}, nil
		case "create_task":
			if len(next.Objectives) < 1 || len(next.Objectives) > 3 || count+len(next.Objectives) > 8 {
				return Outcome{}, errors.New("分析任务数量超出范围")
			}
			count += len(next.Objectives)
			batch := make([]Task, len(next.Objectives))
			group, work := errgroup.WithContext(ctx)
			for i, objective := range next.Objectives {
				info := map[string]any{"id": uuid.NewString(), "agent": "QueryAgent", "capability": "data.query"}
				cb.OnEvent("task.created", info)
				group.Go(func() error {
					cb.OnEvent("task.claimed", info)
					table, ev, msg, err := cb.RunSubtask(work, objective)
					if err != nil {
						return err
					}
					if ev.ID == "" {
						return fmt.Errorf("子任务未得到结果: %s", msg)
					}
					batch[i] = Task{ID: ev.ID, Objective: objective, Table: table, Evidence: ev}
					cb.OnEvent("task.completed", info)
					return nil
				})
			}
			if err := group.Wait(); err != nil {
				return Outcome{}, err
			}
			for _, t := range batch {
				cb.OnEvidence(t.Evidence)
			}
			board = append(board, batch...)
			feedback = ""
		case "report":
			if len(board) == 0 || next.Message == "" {
				return Outcome{}, errors.New("缺少分析证据")
			}
			input["report"] = next.Message
			var check Verdict
			if err := cb.Predict(ctx, "result.review", `返回 {"approved":true,"issue":"","resultId":""}。审核报告和实际证据。`, input, &check); err != nil {
				return Outcome{}, err
			}
			if !check.Approved {
				feedback = check.Issue
				cb.OnEvent("review.rejected", map[string]any{"issue": feedback})
				for i, t := range board {
					if t.ID == check.ResultID {
						feedback += " 重新执行：" + t.Objective
						board = append(board[:i], board[i+1:]...)
						break
					}
				}
				continue
			}
			cb.OnEvent("review.approved", map[string]any{"type": "report"})
			tables := make([]query.Table, 0, len(board))
			for _, t := range board {
				tables = append(tables, t.Table)
			}
			return Outcome{Message: next.Message, Tables: tables}, nil
		default:
			return Outcome{}, errors.New("未知分析动作")
		}
	}
	return Outcome{}, errors.New("分析超过轮次上限")
}
