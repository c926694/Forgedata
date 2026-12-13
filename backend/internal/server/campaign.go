package server

import (
	"encoding/json"
	"github.com/c926694/Forgedata/backend/internal/query"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"os"
)

type campaign struct {
	ID            string           `json:"campaign"`
	First         string           `json:"first"`
	Last          string           `json:"last"`
	Units         int              `json:"units"`
	Matched       int              `json:"matched"`
	Orders        int              `json:"orders"`
	MatchedOrders int              `json:"matched_orders"`
	Revenue       float64          `json:"revenue"`
	Products      []map[string]any `json:"products,omitempty"`
	Audiences     []map[string]any `json:"audiences,omitempty"`
}

func (s *Server) campaignRoutes(api *gin.RouterGroup) {
	api.GET("/campaigns", s.campaigns)
	api.GET("/campaigns/:id", s.campaigns)
	api.GET("/campaigns/:id/audiences", s.campaigns)
	api.POST("/campaigns/analyze", s.campaigns)
	api.POST("/campaigns/:id/cards", s.campaigns)
}
func reports(c *gin.Context) ([]campaign, bool) {
	rows := []campaign{}
	path := os.Getenv("CAMPAIGNS_FILE")
	if path == "" {
		path = "../.local/campaigns.json"
	}
	data, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return rows, true
	}
	if failed(c, err) {
		return nil, false
	}
	err = json.Unmarshal(data, &rows)
	return rows, !failed(c, err)
}
func (s *Server) campaigns(c *gin.Context) {
	rows, ok := reports(c)
	if !ok {
		return
	}
	id := c.Param("id")
	if id != "" {
		for _, item := range rows {
			if item.ID != id {
				continue
			}
			if c.Request.Method == "POST" {
				var in struct {
					Board string `binding:"required,max=160"`
				}
				if !bind(c, &in) {
					return
				}
				p := principal(c)
				key := uuid.NewString()
				_, err := s.App.ExecContext(c, "INSERT INTO cards(id,tenant_id,account_id,board,title,chart,shared,statements,campaign,version) VALUES(?,?,?,?,?,'table',0,JSON_ARRAY(),?,1)", key, p.Tenant, p.Account, in.Board, "活动 "+id+" 核销商品", id)
				if !failed(c, err) {
					c.JSON(201, gin.H{"id": key})
				}
			} else if c.FullPath() == "/api/campaigns/:id/audiences" {
				c.JSON(200, item.Audiences)
			} else {
				c.JSON(200, item.Products)
			}
			return
		}
		fail(c, 404, "活动不存在")
		return
	}
	if c.Request.Method == "GET" {
		for i := range rows {
			rows[i].Products = nil
			rows[i].Audiences = nil
		}
		c.JSON(200, rows)
		return
	}
	var in struct {
		Current  string
		Question string `binding:"required,max=1000"`
		Previous string
	}
	if !bind(c, &in) {
		return
	}
	if len(rows) == 0 {
		fail(c, 400, "请导入活动数据")
		return
	}
	for i := range rows {
		rows[i].Products = rows[i].Products[:min(3, len(rows[i].Products))]
	}
	var out struct {
		Campaign string `json:"campaign"`
		Reason   string `json:"reason"`
		Answer   string `json:"answer"`
	}
	if failed(c, s.Agent.Campaign(c.Request.Context(), map[string]any{"question": in.Question, "current": in.Current, "campaigns": rows, "previous": in.Previous}, &out)) {
		return
	}
	for _, row := range rows {
		if row.ID == out.Campaign {
			c.JSON(200, out)
			return
		}
	}
	fail(c, 502, "模型未选中有效活动")
}
func (s *Server) campaignCard(c *gin.Context, id string) {
	rows, ok := reports(c)
	if !ok {
		return
	}
	for _, item := range rows {
		if item.ID == id {
			table := query.Table{Kind: "combined_query", Source: "campaigns", Rows: item.Products, Metrics: []query.Metric{}}
			for _, pair := range [][2]string{{"product", "商品"}, {"sku", "商品编号"}, {"units", "销量"}, {"matched", "匹配件数"}, {"remaining", "未匹配件数"}, {"orders", "匹配订单"}} {
				table.Columns = append(table.Columns, query.Column{Key: pair[0], Label: pair[1]})
			}
			c.JSON(200, table)
			return
		}
	}
	fail(c, 404, "活动不存在")
}
