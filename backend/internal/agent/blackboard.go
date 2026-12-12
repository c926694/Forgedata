package agent

import (
	"context"
	"errors"
	"fmt"
	"github.com/c926694/Forgedata/backend/internal/query"
	"github.com/google/uuid"
	"golang.org/x/sync/errgroup"
)

type plan struct {
	Action     string
	Objectives []string
	Message    string
	ResultID   string
}
type task struct {
	ID, Objective string
	Result        Result
	Output        Evidence
}

// 每次运行有独立任务板。规划和复核读取已完成任务，子任务仅写入自己的位置。
func (r *execution) collaborate(ctx context.Context) (Result, error) {
	board := []task{}
	var feedback string
	count := 0
	for revision := 0; revision < 6; revision++ {
		input := r.input(r.Question)
		observations := []Evidence{}
		for _, t := range board {
			observations = append(observations, t.Output)
		}
		input["evidence"] = observations
		input["feedback"] = feedback
		input["remaining"] = 8 - count
		var next plan
		if err := r.predict(ctx, "analysis.plan", `返回 {"action":"create_task","objectives":["完整查询目标"],"message":"","resultId":""}。每次至多三项，独立任务同时提出。objectives 写明具体年月、指标、限定条件和分组。已有充分证据时 action=report，message 给出中文分析。用户必须补充信息时 action=clarify。`, input, &next); err != nil {
			return Result{}, err
		}
		switch next.Action {
		case "clarify":
			return Result{Status: "clarification", Message: next.Message}, nil
		case "create_task":
			if len(next.Objectives) < 1 || len(next.Objectives) > 3 || count+len(next.Objectives) > 8 {
				return Result{}, errors.New("分析任务数量超出范围")
			}
			count += len(next.Objectives)
			batch := make([]task, len(next.Objectives))
			group, work := errgroup.WithContext(ctx)
			for i, objective := range next.Objectives {
				info := Data{"id": uuid.NewString(), "agent": "QueryAgent", "capability": "data.query"}
				r.event("task.created", info)
				group.Go(func() error {
					r.event("task.claimed", info)
					result, ev, err := r.ask(work, objective, false)
					if err != nil {
						return err
					}
					if ev.ID == "" {
						return fmt.Errorf("子任务未得到结果: %s", result.Message)
					}
					batch[i] = task{ev.ID, objective, result, ev}
					r.event("task.completed", info)
					return nil
				})
			}
			if err := group.Wait(); err != nil {
				return Result{}, err
			}
			for _, t := range batch {
				r.evidence = append(r.evidence, t.Output)
			}
			board = append(board, batch...)
			feedback = ""
		case "report":
			if len(board) == 0 || next.Message == "" {
				return Result{}, errors.New("缺少分析证据")
			}
			input["report"] = next.Message
			var check verdict
			if err := r.predict(ctx, "result.review", `返回 {"approved":true,"issue":"","resultId":""}。审核报告和实际证据。`, input, &check); err != nil {
				return Result{}, err
			}
			if !check.Approved {
				feedback = check.Issue
				r.event("review.rejected", Data{"issue": feedback})
				for i, t := range board {
					if t.ID == check.ResultID {
						feedback += " 重新执行：" + t.Objective
						board = append(board[:i], board[i+1:]...)
						break
					}
				}
				continue
			}
			r.event("review.approved", Data{"type": "report"})
			tables := []query.Table{}
			for _, t := range board {
				tables = append(tables, t.Result.Payload.(query.Table))
			}
			return Result{Message: next.Message, Payload: Data{"kind": "query_tables", "tables": tables}}, nil
		default:
			return Result{}, errors.New("未知分析动作")
		}
	}
	return Result{}, errors.New("分析超过轮次上限")
}
