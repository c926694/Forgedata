CREATE TABLE queries (
 id CHAR(36) PRIMARY KEY COMMENT '查询编号',
 tenant_id CHAR(36) NOT NULL COMMENT '工作区',
 account_id CHAR(36) NOT NULL COMMENT '操作人',
 dataset_id CHAR(36) NOT NULL COMMENT '数据集',
 name VARCHAR(140) COMMENT '保存名称，空值表示执行历史',
 query_text TEXT NOT NULL COMMENT '查询语句',
 row_count INT COMMENT '实际返回行数',
 elapsed_ms INT COMMENT '耗时毫秒',
 created_at DATETIME(6) DEFAULT CURRENT_TIMESTAMP(6) COMMENT '操作时间',
 INDEX(tenant_id,account_id,dataset_id,created_at)
) COMMENT='个人 SQL 脚本与运行记录';
